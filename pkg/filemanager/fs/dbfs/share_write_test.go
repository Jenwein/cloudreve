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

func TestCanModify(t *testing.T) {
	child := testFile(testChildID, testOwnerID)
	root := testFile(testShareRoot, testOwnerID)

	cases := []struct {
		name     string
		viewer   int
		level    types.ShareWritable
		allowed  []int
		target   *File
		required types.ShareWritable
		want     bool
	}{
		{"owner always", testOwnerID, types.ShareWritableNone, nil, child, types.ShareWritableFull, true},
		{"read-only share", testWriterID, types.ShareWritableNone, []int{testWriterID}, child, types.ShareWritableUpload, false},
		{"empty allow list is read-only", testWriterID, types.ShareWritableFull, nil, child, types.ShareWritableUpload, false},
		{"not in allow list", testStrangerID, types.ShareWritableFull, []int{testWriterID}, child, types.ShareWritableUpload, false},
		{"anonymous", 0, types.ShareWritableFull, []int{0}, child, types.ShareWritableUpload, false},
		{"upload level uploads", testWriterID, types.ShareWritableUpload, []int{testWriterID}, child, types.ShareWritableUpload, true},
		{"upload level cannot delete", testWriterID, types.ShareWritableUpload, []int{testWriterID}, child, types.ShareWritableFull, false},
		{"full level deletes", testWriterID, types.ShareWritableFull, []int{testWriterID}, child, types.ShareWritableFull, true},
		{"full level uploads into root", testWriterID, types.ShareWritableFull, []int{testWriterID}, root, types.ShareWritableUpload, true},
		{"share root stays with owner", testWriterID, types.ShareWritableFull, []int{testWriterID}, root, types.ShareWritableFull, false},
		{"file of another owner", testWriterID, types.ShareWritableFull, []int{testWriterID}, testFile(testChildID, testStrangerID), types.ShareWritableUpload, false},
		{"unknown level", testWriterID, types.ShareWritable("admin"), []int{testWriterID}, child, types.ShareWritableUpload, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			n := testShareNavigator(c.viewer, c.level, c.allowed...)
			f := &DBFS{user: n.user}
			if got := f.canModify(context.Background(), n, c.target, c.required); got != c.want {
				t.Fatalf("canModify = %v, want %v", got, c.want)
			}
		})
	}
}

func TestCanModifyOutsideShare(t *testing.T) {
	f := &DBFS{user: &ent.User{ID: testWriterID}}
	target := testFile(testChildID, testOwnerID)

	if f.canModify(context.Background(), &myNavigator{}, target, types.ShareWritableUpload) {
		t.Fatal("non-owner must not modify through the my navigator")
	}

	ctx := context.WithValue(context.Background(), ByPassOwnerCheckCtxKey{}, true)
	if !f.canModify(ctx, &myNavigator{}, target, types.ShareWritableFull) {
		t.Fatal("bypass context must allow")
	}
}

func TestCanModifySingleFileShare(t *testing.T) {
	n := testShareNavigator(testWriterID, types.ShareWritableFull, testWriterID)
	n.singleFileShare = true
	f := &DBFS{user: n.user}
	if f.canModify(context.Background(), n, testFile(testChildID, testOwnerID), types.ShareWritableUpload) {
		t.Fatal("single file shares are read-only")
	}
}

func TestShareNavigatorCapabilities(t *testing.T) {
	full := testShareNavigator(testWriterID, types.ShareWritableFull, testWriterID)
	upload := testShareNavigator(testWriterID, types.ShareWritableUpload, testWriterID)
	stranger := testShareNavigator(testStrangerID, types.ShareWritableFull, testWriterID)
	owner := testShareNavigator(testOwnerID, types.ShareWritableFull, testWriterID)

	for _, n := range []*shareNavigator{full, upload, stranger, owner} {
		n.baseNavigator = &baseNavigator{}
	}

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
