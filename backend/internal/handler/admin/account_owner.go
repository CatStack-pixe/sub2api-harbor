package admin

import (
	"context"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func sameOptionalUserID(left, right *int64) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func validateAccountOwnerResources(
	ctx context.Context,
	adminService service.AdminService,
	ownerUserID *int64,
	proxyID *int64,
	groupIDs []int64,
) error {
	if ownerUserID != nil {
		user, err := adminService.GetUser(ctx, *ownerUserID)
		if err != nil || user == nil || user.Role != service.RoleUser || user.Status != service.StatusActive || !user.PrivatePoolEnabled {
			return infraerrors.BadRequest("INVALID_ACCOUNT_OWNER", "selected account owner must be an active user with private pool enabled")
		}
		if proxyID == nil {
			return infraerrors.BadRequest("PRIVATE_ACCOUNT_PROXY_REQUIRED", "accounts assigned to a user must use one of that user's proxies")
		}
		if len(groupIDs) == 0 {
			return infraerrors.BadRequest("PRIVATE_ACCOUNT_GROUP_REQUIRED", "accounts assigned to a user must belong to one of that user's groups")
		}
	}

	if proxyID != nil {
		proxy, err := adminService.GetProxy(ctx, *proxyID)
		if err != nil {
			return err
		}
		if proxy == nil || !sameOptionalUserID(proxy.OwnerUserID, ownerUserID) {
			return infraerrors.BadRequest("ACCOUNT_PROXY_OWNER_MISMATCH", "account and proxy must belong to the same owner")
		}
	}
	for _, groupID := range groupIDs {
		group, err := adminService.GetGroup(ctx, groupID)
		if err != nil {
			return err
		}
		if group == nil || !sameOptionalUserID(group.OwnerUserID, ownerUserID) {
			return infraerrors.BadRequest("ACCOUNT_GROUP_OWNER_MISMATCH", "account and group must belong to the same owner")
		}
	}
	return nil
}
