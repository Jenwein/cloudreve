package share

import (
	"fmt"
	"slices"
	"strings"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/user"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"github.com/gin-gonic/gin"
)

// resolveAllowedUsers turns the emails of users allowed to write through a share
// link into user IDs. The share owner is skipped; unknown or inactive users are rejected.
func resolveAllowedUsers(c *gin.Context, owner *ent.User, emails []string) ([]int, error) {
	userClient := dependency.FromContext(c).UserClient()
	ids := make([]int, 0, len(emails))
	for _, email := range emails {
		email = strings.TrimSpace(email)
		if email == "" {
			continue
		}

		u, err := userClient.GetByEmail(c, email)
		if err != nil || u.Status != user.StatusActive {
			return nil, serializer.NewError(serializer.CodeParamErr, fmt.Sprintf("User %q not found", email), err)
		}

		if u.ID == owner.ID || slices.Contains(ids, u.ID) {
			continue
		}

		ids = append(ids, u.ID)
	}

	return ids, nil
}
