package types

import "slices"

// ShareWritable is the write access level a share link grants to its allowed users.
type ShareWritable string

const (
	// ShareWritableNone keeps the share link read-only.
	ShareWritableNone = ShareWritable("")
	// ShareWritableUpload allows uploading files and creating folders.
	ShareWritableUpload = ShareWritable("upload")
	// ShareWritableFull additionally allows renaming, moving, deleting and overwriting.
	ShareWritableFull = ShareWritable("full")
)

// Valid reports whether w is a known level.
func (w ShareWritable) Valid() bool {
	return w == ShareWritableNone || w == ShareWritableUpload || w == ShareWritableFull
}

// Allows reports whether level w includes the required level.
func (w ShareWritable) Allows(required ShareWritable) bool {
	switch required {
	case ShareWritableNone:
		return true
	case ShareWritableUpload:
		return w == ShareWritableUpload || w == ShareWritableFull
	case ShareWritableFull:
		return w == ShareWritableFull
	}
	return false
}

// WriteLevelFor returns the write level these share props grant to user uid.
// A share with no allowed users is read-only for everyone.
func (p *ShareProps) WriteLevelFor(uid int) ShareWritable {
	if p == nil || !p.Writable.Valid() || len(p.AllowedUsers) == 0 {
		return ShareWritableNone
	}

	if !slices.Contains(p.AllowedUsers, uid) {
		return ShareWritableNone
	}

	return p.Writable
}
