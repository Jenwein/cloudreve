package dbfs

import (
	"context"

	"github.com/cloudreve/Cloudreve/v4/application/constants"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
)

// Writable share links: the share owner lets a list of logged-in users write into
// the shared folder through the share link. New files belong to, and count against
// the quota of, the share owner.

var (
	// shareUploadNavigatorCapability is the capability of a share link with "upload" access.
	shareUploadNavigatorCapability = &boolset.BooleanSet{}
	// shareFullNavigatorCapability is the capability of a share link with "full" access.
	shareFullNavigatorCapability = &boolset.BooleanSet{}
)

func init() {
	readOnly := map[NavigatorCapability]bool{
		NavigatorCapabilityDownloadFile:   true,
		NavigatorCapabilityListChildren:   true,
		NavigatorCapabilityGenerateThumb:  true,
		NavigatorCapabilityLockFile:       true,
		NavigatorCapabilityInfo:           true,
		NavigatorCapabilityVersionControl: true,
		NavigatorCapabilityEnterFolder:    true,
		NavigatorCapabilityModifyProps:    true,
	}

	upload := map[NavigatorCapability]bool{
		NavigatorCapabilityCreateFile: true,
		NavigatorCapabilityUploadFile: true,
	}
	for k, v := range readOnly {
		upload[k] = v
	}
	boolset.Sets(upload, shareUploadNavigatorCapability)

	full := map[NavigatorCapability]bool{
		NavigatorCapabilityRenameFile: true,
		NavigatorCapabilitySoftDelete: true,
	}
	for k, v := range upload {
		full[k] = v
	}
	boolset.Sets(full, shareFullNavigatorCapability)
}

// shareWriteLevel returns the write level the loaded share grants to the current user.
// The share owner keeps the read-only share view; anonymous users never get write access.
func (n *shareNavigator) shareWriteLevel() types.ShareWritable {
	if n.share == nil || n.owner == nil || inventory.IsAnonymousUser(n.user) || n.user.ID == n.owner.ID {
		return types.ShareWritableNone
	}

	return n.share.Props.WriteLevelFor(n.user.ID)
}

// shareCapability returns the navigator capability for the given write level.
func shareCapability(level types.ShareWritable) *boolset.BooleanSet {
	switch level {
	case types.ShareWritableFull:
		return shareFullNavigatorCapability
	case types.ShareWritableUpload:
		return shareUploadNavigatorCapability
	}
	return shareNavigatorCapability
}

// canModify reports whether the current user may act on target itself (rename, delete,
// move it, overwrite it), resolved through navigator, with the required share write
// level. The shared folder itself stays with its owner. File owners and system
// operations (ByPassOwnerCheckCtxKey) are always allowed.
func (f *DBFS) canModify(ctx context.Context, navigator Navigator, target *File, required types.ShareWritable) bool {
	return f.canWrite(ctx, navigator, target, required, false)
}

// canWriteInto reports whether the current user may add children to folder (create,
// upload, move into), resolved through navigator, with the required share write level.
// The shared folder itself is a valid destination.
func (f *DBFS) canWriteInto(ctx context.Context, navigator Navigator, folder *File, required types.ShareWritable) bool {
	return f.canWrite(ctx, navigator, folder, required, true)
}

func (f *DBFS) canWrite(ctx context.Context, navigator Navigator, target *File, required types.ShareWritable, intoFolder bool) bool {
	if _, ok := ctx.Value(ByPassOwnerCheckCtxKey{}).(bool); ok {
		return true
	}

	if target == nil {
		return false
	}

	if target.OwnerID() == f.user.ID {
		return true
	}

	n, ok := navigator.(*shareNavigator)
	if !ok || n.share == nil || n.shareRoot == nil || n.singleFileShare {
		return false
	}

	if target.OwnerID() != n.owner.ID {
		return false
	}

	if !intoFolder && target.ID() == n.shareRoot.ID() {
		return false
	}

	return n.shareWriteLevel().Allows(required)
}

// sameShare reports whether both URIs point into the same share link.
func sameShare(src, dst *fs.URI, hasher hashid.Encoder, uid int) bool {
	if src.FileSystem() != constants.FileSystemShare || dst.FileSystem() != constants.FileSystemShare {
		return false
	}

	hashedUid := hashid.EncodeUserID(hasher, uid)
	return src.ID(hashedUid) == dst.ID(hashedUid)
}
