package dbfs

import (
	"context"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
)

const (
	testOwnerID    = 1
	testWriterID   = 2
	testStrangerID = 3
	testShareRoot  = 100
	testChildID    = 101
)

func testShareNavigator(viewer int, level types.ShareWritable, allowed ...int) *shareNavigator {
	return &shareNavigator{
		user:      &ent.User{ID: viewer},
		owner:     &ent.User{ID: testOwnerID},
		share:     &ent.Share{Props: &types.ShareProps{Writable: level, AllowedUsers: allowed}},
		shareRoot: &File{Model: &ent.File{ID: testShareRoot, OwnerID: testOwnerID}},
	}
}

func testFile(id, owner int) *File {
	return &File{Model: &ent.File{ID: id, OwnerID: owner}}
}

func TestShareWrite(t *testing.T) {
	child := testFile(testChildID, testOwnerID)
	root := testFile(testShareRoot, testOwnerID)
	writer := []int{testWriterID}

	cases := []struct {
		name     string
		into     bool // canWriteInto (add children to a folder) instead of canModify (act on the target)
		viewer   int
		level    types.ShareWritable
		allowed  []int
		target   *File
		required types.ShareWritable
		want     bool
	}{
		{"owner always", false, testOwnerID, types.ShareWritableNone, nil, root, types.ShareWritableFull, true},
		{"read-only share", true, testWriterID, types.ShareWritableNone, writer, child, types.ShareWritableUpload, false},
		{"empty allow list is read-only", true, testWriterID, types.ShareWritableFull, nil, child, types.ShareWritableUpload, false},
		{"not in allow list", true, testStrangerID, types.ShareWritableFull, writer, child, types.ShareWritableUpload, false},
		{"anonymous", true, 0, types.ShareWritableFull, []int{0}, child, types.ShareWritableUpload, false},
		{"unknown level", true, testWriterID, types.ShareWritable("admin"), writer, child, types.ShareWritableUpload, false},
		{"file of another owner", true, testWriterID, types.ShareWritableFull, writer, testFile(testChildID, testStrangerID), types.ShareWritableUpload, false},

		{"upload level uploads into subfolder", true, testWriterID, types.ShareWritableUpload, writer, child, types.ShareWritableUpload, true},
		{"upload level uploads into share root", true, testWriterID, types.ShareWritableUpload, writer, root, types.ShareWritableUpload, true},
		{"upload level cannot delete", false, testWriterID, types.ShareWritableUpload, writer, child, types.ShareWritableFull, false},
		{"upload level cannot move into folder", true, testWriterID, types.ShareWritableUpload, writer, child, types.ShareWritableFull, false},

		{"full level deletes or overwrites", false, testWriterID, types.ShareWritableFull, writer, child, types.ShareWritableFull, true},
		{"full level moves into share root", true, testWriterID, types.ShareWritableFull, writer, root, types.ShareWritableFull, true},
		{"share root itself cannot be renamed or deleted", false, testWriterID, types.ShareWritableFull, writer, root, types.ShareWritableFull, false},
		{"share root itself is never a writer's target", false, testWriterID, types.ShareWritableFull, writer, root, types.ShareWritableUpload, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			n := testShareNavigator(c.viewer, c.level, c.allowed...)
			f := &DBFS{user: n.user}
			got := f.canModify(context.Background(), n, c.target, c.required)
			if c.into {
				got = f.canWriteInto(context.Background(), n, c.target, c.required)
			}
			if got != c.want {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestShareWriteOutsideShare(t *testing.T) {
	f := &DBFS{user: &ent.User{ID: testWriterID}}
	target := testFile(testChildID, testOwnerID)

	if f.canModify(context.Background(), &myNavigator{}, target, types.ShareWritableUpload) ||
		f.canWriteInto(context.Background(), &myNavigator{}, target, types.ShareWritableUpload) {
		t.Fatal("non-owner must not write through the my navigator")
	}

	ctx := context.WithValue(context.Background(), ByPassOwnerCheckCtxKey{}, true)
	if !f.canModify(ctx, &myNavigator{}, target, types.ShareWritableFull) {
		t.Fatal("bypass context must allow")
	}
}

func TestShareWriteBeforeShareLoaded(t *testing.T) {
	n := testShareNavigator(testWriterID, types.ShareWritableFull, testWriterID)
	n.share = nil
	f := &DBFS{user: n.user}
	if f.canWriteInto(context.Background(), n, testFile(testChildID, testOwnerID), types.ShareWritableUpload) {
		t.Fatal("write must be refused while the share is not loaded")
	}
}

func TestShareWriteSingleFileShare(t *testing.T) {
	n := testShareNavigator(testWriterID, types.ShareWritableFull, testWriterID)
	n.singleFileShare = true
	f := &DBFS{user: n.user}
	if f.canWriteInto(context.Background(), n, testFile(testChildID, testOwnerID), types.ShareWritableUpload) {
		t.Fatal("single file shares are read-only")
	}
}

func TestShareNavigatorCapabilities(t *testing.T) {
	full := testShareNavigator(testWriterID, types.ShareWritableFull, testWriterID)
	upload := testShareNavigator(testWriterID, types.ShareWritableUpload, testWriterID)
	stranger := testShareNavigator(testStrangerID, types.ShareWritableFull, testWriterID)
	owner := testShareNavigator(testOwnerID, types.ShareWritableFull, testWriterID)

	check := func(name string, n *shareNavigator, capability NavigatorCapability, want bool) {
		t.Helper()
		if got := shareCapability(n.shareWriteLevel()).Enabled(int(capability)); got != want {
			t.Fatalf("%s: capability %d = %v, want %v", name, capability, got, want)
		}
	}

	check("full", full, NavigatorCapabilityUploadFile, true)
	check("full", full, NavigatorCapabilitySoftDelete, true)
	check("full", full, NavigatorCapabilityRenameFile, true)
	check("full", full, NavigatorCapabilityDeleteFile, false)
	check("upload", upload, NavigatorCapabilityUploadFile, true)
	check("upload", upload, NavigatorCapabilityCreateFile, true)
	check("upload", upload, NavigatorCapabilitySoftDelete, false)
	check("upload", upload, NavigatorCapabilityRenameFile, false)
	check("stranger", stranger, NavigatorCapabilityUploadFile, false)
	check("owner", owner, NavigatorCapabilityUploadFile, false)
	check("owner", owner, NavigatorCapabilityDownloadFile, true)
}
