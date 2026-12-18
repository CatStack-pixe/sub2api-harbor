package admin

import (
	"context"
	"log/slog"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

type resourceOwners map[int64]*service.AdminResourceOwner

func (owners resourceOwners) get(id *int64) *service.AdminResourceOwner {
	if id == nil {
		return nil
	}
	return owners[*id]
}

// Resource read permissions alone do not grant access to user identities.
func resourceOwnersForPage[T any](ctx context.Context, svc service.AdminService, rows []T, ownerID func(*T) *int64) resourceOwners {
	if adminaccess.RestrictedFromContext(ctx) != nil {
		return nil
	}
	seen := make(map[int64]bool)
	var ids []int64
	for i := range rows {
		if id := ownerID(&rows[i]); id != nil && !seen[*id] {
			seen[*id] = true
			ids = append(ids, *id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	lookup, ok := svc.(interface {
		GetResourceOwners(context.Context, []int64) (map[int64]*service.AdminResourceOwner, error)
	})
	if !ok {
		return nil
	}
	owners, err := lookup.GetResourceOwners(ctx, ids)
	if err != nil {
		// Keep the list usable with owner IDs if the optional lookup fails.
		slog.WarnContext(ctx, "failed to load admin resource owners", "error", err)
		return nil
	}
	return owners
}
