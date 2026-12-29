//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestValidateDeepSeekAccountCredentials(t *testing.T) {
	tests := []struct {
		name        string
		accountType string
		credentials map[string]any
		wantErr     string
	}{
		{
			name:        "api key with default base url",
			accountType: AccountTypeAPIKey,
			credentials: map[string]any{"api_key": "sk-deepseek"},
		},
		{
			name:        "api key with custom base url",
			accountType: AccountTypeAPIKey,
			credentials: map[string]any{"api_key": "sk-deepseek", "base_url": "https://relay.example/v1"},
		},
		{
			name:        "missing api key",
			accountType: AccountTypeAPIKey,
			credentials: map[string]any{},
			wantErr:     "DEEPSEEK_API_KEY_REQUIRED",
		},
		{
			name:        "wrong account type",
			accountType: AccountTypeOAuth,
			credentials: map[string]any{"api_key": "sk-deepseek"},
			wantErr:     "DEEPSEEK_ACCOUNT_TYPE_UNSUPPORTED",
		},
		{
			name:        "relative base url",
			accountType: AccountTypeAPIKey,
			credentials: map[string]any{"api_key": "sk-deepseek", "base_url": "/v1"},
			wantErr:     "DEEPSEEK_BASE_URL_INVALID",
		},
		{
			name:        "unsupported base url scheme",
			accountType: AccountTypeAPIKey,
			credentials: map[string]any{"api_key": "sk-deepseek", "base_url": "ftp://relay.example/v1"},
			wantErr:     "DEEPSEEK_BASE_URL_INVALID",
		},
		{
			name:        "non-string base url",
			accountType: AccountTypeAPIKey,
			credentials: map[string]any{"api_key": "sk-deepseek", "base_url": 123},
			wantErr:     "DEEPSEEK_BASE_URL_INVALID",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateAccountCredentials(PlatformDeepSeek, tt.accountType, tt.credentials)
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			require.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestAccountGroupPlatformAssignmentIsUnrestricted(t *testing.T) {
	groups := &groupRepoStubForAdmin{getByIDByID: map[int64]*Group{
		1: {ID: 1, Platform: PlatformOpenAI},
		2: {ID: 2, Platform: PlatformComposite},
	}}

	require.NoError(t, validateAccountGroupPlatforms(context.Background(), groups, PlatformDeepSeek, []int64{1, 2}))
	require.NoError(t, validateAccountGroupPlatforms(context.Background(), groups, PlatformKimi, []int64{1, 2}))
	require.NoError(t, validateAccountGroupPlatforms(context.Background(), groups, PlatformTokenRhythm, []int64{1, 2}))
}

func TestAccountGroupPlatformAssignmentMatrixAllowsEveryValidPair(t *testing.T) {
	platforms := domain.ConcretePlatformIDs()
	groups := make(map[int64]*Group, len(platforms)+1)
	groupIDs := make([]int64, 0, len(platforms)+1)
	for i, platform := range platforms {
		id := int64(i + 1)
		groups[id] = &Group{ID: id, Platform: platform}
		groupIDs = append(groupIDs, id)
	}
	compositeID := int64(len(platforms) + 1)
	groups[compositeID] = &Group{ID: compositeID, Platform: PlatformComposite}
	groupIDs = append(groupIDs, compositeID)
	groupRepo := &groupRepoStubForAdmin{getByIDByID: groups}

	for _, accountPlatform := range platforms {
		require.NoError(t,
			validateAccountGroupPlatforms(context.Background(), groupRepo, accountPlatform, groupIDs),
			"account platform %q should be assignable to every valid group", accountPlatform)
	}
}

func TestValidateAccountGroupPlatformsPreservesGroupExistenceCheck(t *testing.T) {
	groups := &groupRepoStubForAdmin{getByIDByID: map[int64]*Group{}}

	err := validateAccountGroupPlatforms(context.Background(), groups, PlatformOpenAI, []int64{99})

	require.ErrorIs(t, err, ErrGroupNotFound)
}

func TestDeepSeekAccountCompatibilityCapabilities(t *testing.T) {
	account := &Account{
		Platform: PlatformDeepSeek,
		Type:     AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key": "sk-deepseek",
		},
	}

	require.True(t, account.IsDeepSeek())
	require.True(t, account.IsOpenAICompatible())
	require.Equal(t, DeepSeekDefaultBaseURL, account.GetOpenAIBaseURL())
	require.Equal(t, "sk-deepseek", account.GetOpenAIApiKey())
	require.False(t, account.ShouldUseOpenAIResponsesAPI())
	require.True(t, account.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityChatCompletions))
	require.False(t, account.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityResponses))
}
