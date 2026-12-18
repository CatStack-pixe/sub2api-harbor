package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// RegisterUserRoutes 注册用户相关路由（需要认证）
func RegisterUserRoutes(
	v1 *gin.RouterGroup,
	h *handler.Handlers,
	jwtAuth middleware.JWTAuthMiddleware,
	auditLog middleware.AuditLogMiddleware,
	settingService *service.SettingService,
	panelRateLimiter *middleware.PanelRateLimiter,
) {
	authenticated := v1.Group("")
	authenticated.Use(gin.HandlerFunc(jwtAuth))
	authenticated.Use(middleware.BackendModeUserGuard(settingService))
	// 面板全局按用户限流：防止单个账号高频刷接口打爆数据库
	authenticated.Use(panelRateLimiter.Global())
	// 用户管理面变更类操作入审计（含 TOTP 启用/禁用、step-up 验证、密码修改等安全事件）
	authenticated.Use(gin.HandlerFunc(auditLog))
	{
		// 用户接口
		user := authenticated.Group("/user")
		{
			user.GET("/profile", h.User.GetProfile)
			privatePool := user.Group("/private-pool")
			{
				privatePool.GET("/summary", h.PrivatePool.Summary)
				privatePool.GET("/groups", h.PrivatePool.Groups)
				privatePool.POST("/groups", h.PrivatePool.CreateGroup)
				privatePool.PATCH("/groups/:id", h.PrivatePool.UpdateGroup)
				privatePool.DELETE("/groups/:id", h.PrivatePool.DeleteGroup)
				privatePool.GET("/accounts", h.PrivatePool.Accounts)
				privatePool.GET("/accounts/:id", h.PrivatePool.GetAccount)
				privatePool.POST("/accounts/:id/schedulable", h.PrivatePool.SetAccountSchedulable)
				privatePool.GET("/accounts/:id/usage", h.PrivatePool.WithOwnedAccount(h.Admin.Account.GetUsage))
				privatePool.GET("/accounts/:id/today-stats", h.PrivatePool.WithOwnedAccount(h.Admin.Account.GetTodayStats))
				privatePool.POST("/accounts/usage/batch", h.PrivatePool.WithOwnedAccountBatch(h.Admin.Account.GetBatchUsage))
				privatePool.POST("/accounts/today-stats/batch", h.PrivatePool.WithOwnedAccountBatch(h.Admin.Account.GetBatchTodayStats))
				privatePool.POST("/accounts/capacity/batch", h.PrivatePool.WithOwnedAccountBatch(h.Admin.Account.GetPrivatePoolCapacityBatch))
				privatePool.POST("/accounts", h.PrivatePool.CreateAccount)
				privatePool.PATCH("/accounts/:id", h.PrivatePool.UpdateAccount)
				privatePool.DELETE("/accounts/:id", h.PrivatePool.DeleteAccount)
				privatePool.POST("/proxies/batch-group", h.PrivatePool.BatchGroupProxies)
				privatePool.POST("/proxies/batch-delete", h.PrivatePool.BatchDeleteProxies)
				privatePool.POST("/proxies/:id/test", h.PrivatePool.TestProxy)
				privatePool.POST("/proxies/:id/quality-check", h.PrivatePool.CheckProxyQuality)
				// OAuth exchange endpoints return credentials only. Account persistence
				// always goes through the owner-scoped private-pool account handler.
				anthropicOAuth := privatePool.Group("/oauth/anthropic")
				{
					anthropicOAuth.POST("/generate-auth-url", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.OAuth.GenerateAuthURL))
					anthropicOAuth.POST("/generate-setup-token-url", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.OAuth.GenerateSetupTokenURL))
					anthropicOAuth.POST("/exchange-code", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.OAuth.ExchangeCode))
					anthropicOAuth.POST("/exchange-setup-token-code", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.OAuth.ExchangeSetupTokenCode))
					anthropicOAuth.POST("/cookie-auth", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.OAuth.CookieAuth))
					anthropicOAuth.POST("/setup-token-cookie-auth", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.OAuth.SetupTokenCookieAuth))
				}
				openaiOAuth := privatePool.Group("/oauth/openai")
				{
					openaiOAuth.POST("/generate-auth-url", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.OpenAIOAuth.GenerateAuthURL))
					openaiOAuth.POST("/exchange-code", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.OpenAIOAuth.ExchangeCode))
					openaiOAuth.POST("/refresh-token", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.OpenAIOAuth.RefreshToken))
				}
				geminiOAuth := privatePool.Group("/oauth/gemini")
				{
					geminiOAuth.POST("/generate-auth-url", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.GeminiOAuth.GenerateAuthURL))
					geminiOAuth.POST("/exchange-code", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.GeminiOAuth.ExchangeCode))
					geminiOAuth.GET("/capabilities", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.GeminiOAuth.GetCapabilities))
				}
				antigravityOAuth := privatePool.Group("/oauth/antigravity")
				{
					antigravityOAuth.POST("/generate-auth-url", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.AntigravityOAuth.GenerateAuthURL))
					antigravityOAuth.POST("/exchange-code", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.AntigravityOAuth.ExchangeCode))
					antigravityOAuth.POST("/refresh-token", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.AntigravityOAuth.RefreshToken))
				}
				grokOAuth := privatePool.Group("/oauth/grok")
				{
					grokOAuth.POST("/generate-auth-url", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.GrokOAuth.GenerateAuthURL))
					grokOAuth.POST("/exchange-code", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.GrokOAuth.ExchangeCode))
					grokOAuth.POST("/refresh-token", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.GrokOAuth.RefreshToken))
					grokOAuth.POST("/sso-token", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.GrokOAuth.ValidateSSOToken))
					grokOAuth.POST("/password", h.PrivatePool.WithOwnedOAuthProxy(h.Admin.GrokOAuth.AuthorizePassword))
				}
				privatePool.GET("/proxies", h.PrivatePool.Proxies)
				privatePool.PATCH("/proxies/:id", h.PrivatePool.UpdateProxy)
				privatePool.POST("/proxies", h.PrivatePool.CreateProxy)
				privatePool.POST("/proxies/subscription-preview", h.PrivatePool.PreviewProxySubscription)
				privatePool.POST("/proxies/subscription-import", h.PrivatePool.ImportSubscriptionProxies)
				privatePool.DELETE("/proxies/:id", h.PrivatePool.DeleteProxy)
				privatePool.GET("/proxy-groups", h.PrivatePool.ProxyGroups)
				privatePool.POST("/proxy-groups", h.PrivatePool.CreateProxyGroup)
				privatePool.DELETE("/proxy-groups/:id", h.PrivatePool.DeleteProxyGroup)
			}
			if h.MCPOAuth != nil {
				user.GET("/mcp/config", h.MCPOAuth.ConnectionConfig)
				user.GET("/mcp/grants", h.MCPOAuth.ListGrants)
				user.DELETE("/mcp/grants/:id", h.MCPOAuth.RevokeGrant)
				user.GET("/mcp/authorize", h.MCPOAuth.Preview)
				user.POST("/mcp/authorize", h.MCPOAuth.Decide)
			}
			user.PUT("/password", h.User.ChangePassword)
			user.PUT("", h.User.UpdateProfile)
			user.GET("/aff", h.User.GetAffiliate)
			user.POST("/aff/transfer", h.User.TransferAffiliateQuota)
			user.POST("/account-bindings/email/send-code", h.User.SendEmailBindingCode)
			user.POST("/account-bindings/email", h.User.BindEmailIdentity)
			user.DELETE("/account-bindings/:provider", h.User.UnbindIdentity)
			user.POST("/auth-identities/bind/start", h.User.StartIdentityBinding)
			user.GET("/api-keys/:id/usage/daily", panelRateLimiter.Heavy(), h.Usage.GetMyAPIKeyDailyUsage)
			user.GET("/platform-quotas", h.User.GetMyPlatformQuotas)

			// 通知邮箱管理
			notifyEmail := user.Group("/notify-email")
			{
				notifyEmail.POST("/send-code", h.User.SendNotifyEmailCode)
				notifyEmail.POST("/verify", h.User.VerifyNotifyEmail)
				notifyEmail.PUT("/toggle", h.User.ToggleNotifyEmail)
				notifyEmail.DELETE("", h.User.RemoveNotifyEmail)
			}

			// TOTP 双因素认证
			totp := user.Group("/totp")
			{
				totp.GET("/status", h.Totp.GetStatus)
				totp.GET("/verification-method", h.Totp.GetVerificationMethod)
				totp.POST("/send-code", h.Totp.SendVerifyCode)
				totp.POST("/setup", h.Totp.InitiateSetup)
				totp.POST("/enable", h.Totp.Enable)
				totp.POST("/disable", h.Totp.Disable)
				// 敏感操作二次验证：授予当前会话一段时间的 step-up 权限
				totp.POST("/step-up", h.Totp.StepUp)
			}

			passkeys := user.Group("/passkeys")
			{
				passkeys.GET("", h.Passkey.List)
				passkeys.POST("/register/begin", h.Passkey.BeginRegistration)
				passkeys.POST("/register/finish", h.Passkey.FinishRegistration)
				passkeys.PATCH("/:id", h.Passkey.Rename)
				passkeys.DELETE("/:id", h.Passkey.Delete)
			}
		}

		// API Key管理
		keys := authenticated.Group("/keys")
		{
			keys.GET("", h.APIKey.List)
			keys.GET("/:id", h.APIKey.GetByID)
			keys.POST("", h.APIKey.Create)
			keys.PUT("/:id", h.APIKey.Update)
			keys.DELETE("/:id", h.APIKey.Delete)
		}

		// 用户可用分组（非管理员接口）
		groups := authenticated.Group("/groups")
		{
			groups.GET("/available", h.APIKey.GetAvailableGroups)
			groups.GET("/rates", h.APIKey.GetUserGroupRates)
			groups.GET("/:id/models", h.APIKey.GetAvailableGroupModels)
		}

		// 用户可用渠道（非管理员接口）
		channels := authenticated.Group("/channels")
		{
			channels.GET("/available", h.AvailableChannel.List)
		}

		// 使用记录（聚合统计属重查询，叠加更严格的按用户限流）
		usage := authenticated.Group("/usage")
		usage.Use(panelRateLimiter.Heavy())
		{
			usage.GET("", h.Usage.List)
			usage.GET("/errors", h.Usage.ListErrors)
			usage.GET("/errors/:id", h.Usage.GetErrorDetail)
			usage.GET("/:id", h.Usage.GetByID)
			usage.GET("/stats", h.Usage.Stats)
			// User dashboard endpoints
			usage.GET("/dashboard/stats", h.Usage.DashboardStats)
			usage.GET("/dashboard/trend", h.Usage.DashboardTrend)
			usage.GET("/dashboard/models", h.Usage.DashboardModels)
			usage.GET("/dashboard/snapshot-v2", h.Usage.DashboardSnapshotV2)
			usage.POST("/dashboard/api-keys-usage", h.Usage.DashboardAPIKeysUsage)
		}

		// 公告（用户可见）
		announcements := authenticated.Group("/announcements")
		{
			announcements.GET("", h.Announcement.List)
			announcements.POST("/:id/read", h.Announcement.MarkRead)
		}

		// 卡密兑换
		redeem := authenticated.Group("/redeem")
		{
			redeem.POST("", h.Redeem.Redeem)
			redeem.GET("/history", h.Redeem.GetHistory)
		}

		// 用户订阅
		subscriptions := authenticated.Group("/subscriptions")
		{
			subscriptions.GET("", h.Subscription.List)
			subscriptions.GET("/active", h.Subscription.GetActive)
			subscriptions.GET("/progress", h.Subscription.GetProgress)
			subscriptions.GET("/summary", h.Subscription.GetSummary)
		}

		// 渠道监控（用户只读）
		monitors := authenticated.Group("/channel-monitors")
		{
			monitors.GET("", h.ChannelMonitor.List)
			monitors.GET("/:id/status", h.ChannelMonitor.GetStatus)
		}

		// V2 passive views require feature on + mode=v2.
		monitorV2 := authenticated.Group("/channel-monitor-v2")
		monitorV2.Use(panelRateLimiter.Heavy())
		monitorV2.Use(channelMonitorModeV2Guard(settingService))
		{
			monitorV2.GET("/dimensions", h.ChannelMonitorV2.Dimensions)
			monitorV2.GET("/snapshot", h.ChannelMonitorV2.Snapshot)
			monitorV2.GET("/models", h.ChannelMonitorV2.Models)
			monitorV2.GET("/matrix", h.ChannelMonitorV2.Matrix)
			monitorV2.GET("/errors", h.ChannelMonitorV2.Errors)
			monitorV2.GET("/users", h.ChannelMonitorV2.Users)
		}
	}
}
