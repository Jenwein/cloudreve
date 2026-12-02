package explorer

import (
	"context"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
)

// shareWriteSettings returns the write level of share s and the emails of the users
// allowed to write, for the share owner's edit dialog. Deleted users are skipped.
func shareWriteSettings(ctx context.Context, s *ent.Share) (types.ShareWritable, []string) {
	if s.Props == nil || s.Props.Writable == types.ShareWritableNone {
		return types.ShareWritableNone, nil
	}

	userClient := dependency.FromContext(ctx).UserClient()
	emails := make([]string, 0, len(s.Props.AllowedUsers))
	for _, uid := range s.Props.AllowedUsers {
		u, err := userClient.GetByID(ctx, uid)
		if err != nil {
			continue
		}
		emails = append(emails, u.Email)
	}

	return s.Props.Writable, emails
}
