//go:build unit

package handler

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestPrivatePoolGroupOwnersMatch(t *testing.T) {
	t.Parallel()

	ownerA := int64(10)
	ownerB := int64(11)
	publicGroup := &service.Group{}
	privateA := &service.Group{OwnerUserID: &ownerA}
	privateAOther := &service.Group{OwnerUserID: &ownerB}

	require.True(t, privatePoolGroupOwnersMatch(publicGroup, publicGroup))
	require.True(t, privatePoolGroupOwnersMatch(privateA, privateA))
	require.False(t, privatePoolGroupOwnersMatch(publicGroup, privateA))
	require.False(t, privatePoolGroupOwnersMatch(privateA, publicGroup))
	require.False(t, privatePoolGroupOwnersMatch(privateA, privateAOther))
}
