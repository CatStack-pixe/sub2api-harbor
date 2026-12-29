package handler

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	mw "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
	"github.com/gin-gonic/gin"
)

// PrivatePoolHandler exposes the user's management view. Every SQL statement
// scopes resource access by the JWT subject; credential columns are never selected.
type PrivatePoolHandler struct {
	db        *sql.DB
	mihomo    *privatePoolMihomoRuntime
	proxyTest service.AdminService
}

func NewPrivatePoolHandler(db *sql.DB, proxyTest service.AdminService) *PrivatePoolHandler {
	h := &PrivatePoolHandler{db: db, mihomo: newPrivatePoolMihomoRuntime(db), proxyTest: proxyTest}
	if err := h.mihomo.Sync(context.Background()); err != nil {
		log.Printf("private proxy runtime startup failed: %v", err)
	}
	return h
}

// TestProxy checks a private-pool proxy only after verifying the authenticated
// owner and entitlement. The shared admin service handles both direct proxies
// and Mihomo-backed protocols; failure details are intentionally not exposed.
func (h *PrivatePoolHandler) TestProxy(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, valid := pathID(c)
	if !valid {
		return
	}
	var exists bool
	if err := h.db.QueryRowContext(c.Request.Context(),
		`SELECT EXISTS(SELECT 1 FROM proxies WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL)`,
		id, owner).Scan(&exists); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to check private proxy")
		return
	}
	if !exists {
		response.Error(c, http.StatusNotFound, "Proxy not found")
		return
	}
	if h.proxyTest == nil {
		response.Error(c, http.StatusInternalServerError, "Proxy test service is unavailable")
		return
	}
	result, err := h.proxyTest.TestProxy(c.Request.Context(), id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to test private proxy")
		return
	}
	if result == nil {
		response.Error(c, http.StatusInternalServerError, "Unable to test private proxy")
		return
	}
	response.Success(c, sanitizePrivatePoolProxyTestResult(result))
}

func (h *PrivatePoolHandler) CheckProxyQuality(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, valid := pathID(c)
	if !valid {
		return
	}
	var exists bool
	if err := h.db.QueryRowContext(c.Request.Context(),
		`SELECT EXISTS(SELECT 1 FROM proxies WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL)`,
		id, owner).Scan(&exists); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to check private proxy")
		return
	}
	if !exists {
		response.Error(c, http.StatusNotFound, "Proxy not found")
		return
	}
	if h.proxyTest == nil {
		response.Error(c, http.StatusInternalServerError, "Proxy quality service is unavailable")
		return
	}
	result, err := h.proxyTest.CheckProxyQuality(c.Request.Context(), id)
	if err != nil || result == nil {
		response.Error(c, http.StatusInternalServerError, "Unable to check private proxy quality")
		return
	}
	response.Success(c, result)
}

func sanitizePrivatePoolProxyTestResult(result *service.ProxyTestResult) *service.ProxyTestResult {
	safe := *result
	if !safe.Success {
		safe.Message = "Proxy test failed"
		safe.IPAddress = ""
		safe.City = ""
		safe.Region = ""
		safe.Country = ""
		safe.CountryCode = ""
	}
	return &safe
}

func (h *PrivatePoolHandler) Close() error {
	if h.mihomo == nil {
		return nil
	}
	return h.mihomo.Close()
}

func (h *PrivatePoolHandler) owner(c *gin.Context) (int64, bool) {
	subject, ok := mw.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return 0, false
	}
	var enabled bool
	if err := h.db.QueryRowContext(c.Request.Context(),
		`SELECT private_pool_enabled FROM users WHERE id=$1 AND deleted_at IS NULL`, subject.UserID).Scan(&enabled); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to check private pool access")
		return 0, false
	}
	if !enabled {
		response.Error(c, http.StatusForbidden, "Private pool is not enabled")
		return 0, false
	}
	return subject.UserID, true
}

// WithOwnedOAuthProxy checks any proxy supplied to a private-pool OAuth helper
// against the authenticated owner before delegating to the shared token handler.
func (h *PrivatePoolHandler) WithOwnedOAuthProxy(next gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		owner, ok := h.owner(c)
		if !ok {
			return
		}
		var body []byte
		if c.Request.Body != nil {
			var err error
			body, err = io.ReadAll(c.Request.Body)
			if err != nil {
				response.BadRequest(c, "Invalid OAuth request")
				return
			}
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		var input struct {
			ProxyID *int64 `json:"proxy_id"`
		}
		if len(body) > 0 {
			if err := json.Unmarshal(body, &input); err != nil {
				response.BadRequest(c, "Invalid OAuth request")
				return
			}
		}
		if input.ProxyID != nil {
			var valid bool
			if *input.ProxyID < 1 || h.db.QueryRowContext(c.Request.Context(),
				`SELECT EXISTS(SELECT 1 FROM proxies WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL)`,
				*input.ProxyID, owner).Scan(&valid) != nil || !valid {
				response.BadRequest(c, "OAuth proxy is invalid")
				return
			}
		}
		next(c)
	}
}

// WithOwnedAccount checks account ownership before delegating to a shared
// account usage handler.
func (h *PrivatePoolHandler) WithOwnedAccount(next gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		owner, ok := h.owner(c)
		if !ok {
			return
		}
		id, valid := pathID(c)
		if !valid {
			return
		}
		var exists bool
		if err := h.db.QueryRowContext(c.Request.Context(),
			`SELECT EXISTS(SELECT 1 FROM accounts WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL)`,
			id, owner).Scan(&exists); err != nil {
			response.Error(c, http.StatusInternalServerError, "Unable to check private account")
			return
		}
		if !exists {
			response.Error(c, http.StatusNotFound, "Private account not found")
			return
		}
		next(c)
	}
}

// WithOwnedAccountBatch validates every account ID before delegating to a
// shared batch usage handler. The body is restored for the downstream handler.
func (h *PrivatePoolHandler) WithOwnedAccountBatch(next gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		owner, ok := h.owner(c)
		if !ok {
			return
		}
		var body []byte
		if c.Request.Body != nil {
			var err error
			body, err = io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 32*1024))
			if err != nil {
				response.BadRequest(c, "Invalid account usage request")
				return
			}
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		var input struct {
			AccountIDs []int64 `json:"account_ids"`
		}
		if err := json.Unmarshal(body, &input); err != nil {
			response.BadRequest(c, "Invalid account usage request")
			return
		}
		if len(input.AccountIDs) > 500 {
			response.BadRequest(c, "Too many accounts in usage request")
			return
		}
		seen := make(map[int64]struct{}, len(input.AccountIDs))
		ids := make([]int64, 0, len(input.AccountIDs))
		for _, id := range input.AccountIDs {
			if id < 1 {
				response.BadRequest(c, "Invalid account ID")
				return
			}
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
		if len(ids) > 0 {
			var query strings.Builder
			_, _ = query.WriteString(`SELECT id FROM accounts WHERE owner_user_id=$1 AND deleted_at IS NULL AND id IN (`)
			args := make([]any, 0, len(ids)+1)
			args = append(args, owner)
			for i, id := range ids {
				if i > 0 {
					_ = query.WriteByte(',')
				}
				_ = query.WriteByte('$')
				_, _ = query.WriteString(strconv.Itoa(i + 2))
				args = append(args, id)
			}
			_ = query.WriteByte(')')
			rows, err := h.db.QueryContext(c.Request.Context(), query.String(), args...)
			if err != nil {
				response.Error(c, http.StatusInternalServerError, "Unable to check private account")
				return
			}
			ownedCount := 0
			for rows.Next() {
				var id int64
				if err := rows.Scan(&id); err != nil {
					_ = rows.Close()
					response.Error(c, http.StatusInternalServerError, "Unable to check private account")
					return
				}
				ownedCount++
			}
			rowsErr := rows.Err()
			_ = rows.Close()
			if rowsErr != nil {
				response.Error(c, http.StatusInternalServerError, "Unable to check private account")
				return
			}
			if ownedCount != len(ids) {
				response.Error(c, http.StatusNotFound, "Private account not found")
				return
			}
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		c.Set("private_pool_owner_id", owner)
		next(c)
	}
}

type privateGroupInput struct {
	Name        string  `json:"name"`
	Platform    string  `json:"platform"`
	Description *string `json:"description"`
	Status      string  `json:"status"`
}

// Groups returns only the caller's private groups.
func (h *PrivatePoolHandler) Groups(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	rows, err := h.db.QueryContext(c.Request.Context(),
		`SELECT id,name,platform,COALESCE(description,''),status,created_at,updated_at,
			subscription_type,rate_multiplier,
			(SELECT count(*) FROM account_groups ag JOIN accounts a ON a.id=ag.account_id
			 WHERE ag.group_id=groups.id AND a.owner_user_id=groups.owner_user_id)
		 FROM groups WHERE owner_user_id=$1 AND deleted_at IS NULL ORDER BY id DESC`, owner)
	if err != nil {
		response.Error(c, 500, "Unable to list private groups")
		return
	}
	defer func() { _ = rows.Close() }()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id int64
		var name, platform, description, status, subscriptionType string
		var rateMultiplier float64
		var created, updated any
		var accountCount int64
		if err := rows.Scan(&id, &name, &platform, &description, &status, &created, &updated, &subscriptionType, &rateMultiplier, &accountCount); err != nil {
			response.Error(c, 500, "Unable to list private groups")
			return
		}
		items = append(items, map[string]any{"id": id, "name": name, "platform": platform, "description": description, "status": status, "created_at": created, "updated_at": updated, "subscription_type": subscriptionType, "rate_multiplier": rateMultiplier, "account_count": accountCount})
	}
	if rows.Err() != nil {
		response.Error(c, 500, "Unable to list private groups")
		return
	}
	respondPrivateList(c, items)
}

// AdminSetEntitlement is mounted below the authenticated admin user routes.
// The user ID and enable flag are supplied by the admin endpoint, never by the
// private-pool user API.
func (h *PrivatePoolHandler) AdminSetEntitlement(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		return
	}
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid entitlement")
		return
	}
	result, err := h.db.ExecContext(c.Request.Context(),
		`UPDATE users SET private_pool_enabled=$1,updated_at=NOW() WHERE id=$2 AND deleted_at IS NULL`,
		in.Enabled, id)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to update private pool entitlement")
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		response.Error(c, http.StatusNotFound, "User not found")
		return
	}
	response.Success(c, map[string]any{"user_id": id, "private_pool_enabled": in.Enabled})
}

func (h *PrivatePoolHandler) CreateGroup(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in privateGroupInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid group")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Platform = strings.ToLower(strings.TrimSpace(in.Platform))
	if len(in.Name) < 1 || len(in.Name) > 100 || service.ValidateGroupPlatform(in.Platform) != nil {
		response.BadRequest(c, "Name and platform are required")
		return
	}
	status := in.Status
	if status == "" {
		status = "active"
	}
	if status != "active" && status != "disabled" {
		response.BadRequest(c, "Invalid status")
		return
	}
	var id int64
	err := h.db.QueryRowContext(c.Request.Context(), `INSERT INTO groups(owner_user_id,name,platform,description,status,is_exclusive)
		VALUES($1,$2,$3,$4,$5,TRUE) RETURNING id`, owner, in.Name, in.Platform, in.Description, status).Scan(&id)
	if err != nil {
		response.Error(c, 409, "Group conflicts with an existing group")
		return
	}
	if err := enqueuePrivatePoolRebuildDB(c.Request.Context(), h.db); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to schedule private group")
		return
	}
	response.Created(c, map[string]any{"id": id, "name": in.Name, "platform": in.Platform, "description": in.Description, "status": status})
}

func (h *PrivatePoolHandler) UpdateGroup(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, valid := pathID(c)
	if !valid {
		return
	}
	var in privateGroupInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid group")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Platform = strings.ToLower(strings.TrimSpace(in.Platform))
	if len(in.Name) < 1 || len(in.Name) > 100 || service.ValidateGroupPlatform(in.Platform) != nil || (in.Status != "active" && in.Status != "disabled") {
		response.BadRequest(c, "Invalid group fields")
		return
	}
	result, err := h.db.ExecContext(c.Request.Context(), `UPDATE groups SET name=$1,platform=$2,description=$3,status=$4,updated_at=NOW()
		WHERE id=$5 AND owner_user_id=$6 AND deleted_at IS NULL`, in.Name, in.Platform, in.Description, in.Status, id, owner)
	if err != nil {
		response.Error(c, 409, "Group conflicts with an existing group")
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		response.Error(c, 404, "Group not found")
		return
	}
	if err := enqueuePrivatePoolRebuildDB(c.Request.Context(), h.db); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to schedule private group update")
		return
	}
	response.Success(c, map[string]any{"id": id, "name": in.Name, "platform": in.Platform, "description": in.Description, "status": in.Status})
}

func (h *PrivatePoolHandler) DeleteGroup(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, valid := pathID(c)
	if !valid {
		return
	}
	tx, err := h.db.BeginTx(c.Request.Context(), nil)
	if err != nil {
		response.Error(c, 500, "Unable to delete group")
		return
	}
	defer func() { _ = tx.Rollback() }()
	var exists bool
	if err = tx.QueryRowContext(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM groups WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL)`, id, owner).Scan(&exists); err != nil {
		response.Error(c, 500, "Unable to delete group")
		return
	}
	if !exists {
		response.Error(c, 404, "Group not found")
		return
	}
	var used bool
	err = tx.QueryRowContext(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM account_groups WHERE group_id=$1)
		OR EXISTS(SELECT 1 FROM api_keys WHERE group_id=$1 AND deleted_at IS NULL)`, id).Scan(&used)
	if err != nil {
		response.Error(c, 500, "Unable to delete group")
		return
	}
	if used {
		response.Error(c, 409, "Remove account and key bindings before deleting this group")
		return
	}
	_, err = tx.ExecContext(c.Request.Context(), `UPDATE groups SET deleted_at=NOW(),updated_at=NOW() WHERE id=$1 AND owner_user_id=$2`, id, owner)
	if err != nil {
		response.Error(c, 500, "Unable to delete group")
		return
	}
	if err = enqueuePrivatePoolRebuild(c.Request.Context(), tx); err != nil {
		response.Error(c, 500, "Unable to schedule private group deletion")
		return
	}
	if tx.Commit() != nil {
		response.Error(c, 500, "Unable to delete group")
		return
	}
	response.Success(c, map[string]any{"deleted": true})
}

// Accounts exposes non-secret inventory metadata only.
func (h *PrivatePoolHandler) Accounts(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	rows, err := h.db.QueryContext(c.Request.Context(), `SELECT a.id,a.name,a.platform,a.type,a.status,a.proxy_id,a.concurrency,a.priority,
		a.schedulable,a.error_message,a.rate_limit_reset_at,a.overload_until,
		a.temp_unschedulable_until,a.temp_unschedulable_reason,
		NULLIF(a.extra->>'quota_limit','')::double precision,
		NULLIF(a.extra->>'quota_used','')::double precision,
		NULLIF(a.extra->>'quota_daily_limit','')::double precision,
		NULLIF(a.extra->>'quota_daily_used','')::double precision,
		NULLIF(a.extra->>'quota_weekly_limit','')::double precision,
		NULLIF(a.extra->>'quota_weekly_used','')::double precision,
		jsonb_strip_nulls(jsonb_build_object(
			'quota_daily_reset_mode',a.extra->'quota_daily_reset_mode',
			'quota_daily_reset_at',a.extra->'quota_daily_reset_at',
			'quota_daily_start',a.extra->'quota_daily_start',
			'quota_weekly_reset_mode',a.extra->'quota_weekly_reset_mode',
			'quota_weekly_reset_at',a.extra->'quota_weekly_reset_at',
			'quota_weekly_start',a.extra->'quota_weekly_start',
			'window_cost_limit',a.extra->'window_cost_limit',
			'window_cost_sticky_reserve',a.extra->'window_cost_sticky_reserve',
			'max_sessions',a.extra->'max_sessions',
			'session_idle_timeout_minutes',a.extra->'session_idle_timeout_minutes',
			'base_rpm',a.extra->'base_rpm',
			'rpm_strategy',a.extra->'rpm_strategy',
			'rpm_sticky_buffer',a.extra->'rpm_sticky_buffer',
			'model_rate_limits',a.extra->'model_rate_limits',
			'allow_overages',a.extra->'allow_overages',
			'privacy_mode',a.extra->'privacy_mode',
			'openai_compact_mode',a.extra->'openai_compact_mode',
			'openai_compact_supported',a.extra->'openai_compact_supported',
			'openai_compact_checked_at',a.extra->'openai_compact_checked_at',
			'load_code_assist',jsonb_strip_nulls(jsonb_build_object(
				'paidTier',a.extra->'load_code_assist'->'paidTier',
				'currentTier',a.extra->'load_code_assist'->'currentTier'
			)),
			'subscription_tier',a.extra->'subscription_tier',
			'grok_billing_snapshot',jsonb_strip_nulls(jsonb_build_object(
				'plan',a.extra->'grok_billing_snapshot'->'plan'
			)),
			'grok_usage_snapshot',jsonb_strip_nulls(jsonb_build_object(
				'subscription_tier',a.extra->'grok_usage_snapshot'->'subscription_tier'
			)),
			'email_address',a.extra->'email_address',
			'email',a.extra->'email'
		)),
		jsonb_strip_nulls(jsonb_build_object(
			'email',a.credentials->'email',
			'auth_mode',a.credentials->'auth_mode',
			'plan_type',a.credentials->'plan_type',
			'subscription_tier',a.credentials->'subscription_tier',
			'subscription_expires_at',a.credentials->'subscription_expires_at'
		)),
		parent.credentials->>'email',
		a.last_used_at,a.created_at,
		COALESCE((SELECT string_agg(ag.group_id::text, ',' ORDER BY ag.group_id)
			FROM account_groups ag JOIN groups g ON g.id=ag.group_id
				AND g.owner_user_id=a.owner_user_id AND g.deleted_at IS NULL
			WHERE ag.account_id=a.id), '')
		FROM accounts a
		LEFT JOIN accounts parent ON parent.id=a.parent_account_id
			AND parent.owner_user_id=a.owner_user_id AND parent.deleted_at IS NULL
		WHERE a.owner_user_id=$1 AND a.deleted_at IS NULL ORDER BY a.id DESC`, owner)
	if err != nil {
		response.Error(c, 500, "Unable to list private accounts")
		return
	}
	defer func() { _ = rows.Close() }()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id int64
		var name, platform, typ, status string
		var proxyID sql.NullInt64
		var concurrency, priority int
		var schedulable bool
		var errorMessage, tempUnschedulableReason sql.NullString
		var rateLimitResetAt, overloadUntil, tempUnschedulableUntil any
		var quotaLimit, quotaUsed, quotaDailyLimit, quotaDailyUsed, quotaWeeklyLimit, quotaWeeklyUsed sql.NullFloat64
		var safeUsageExtra, safeCredentials []byte
		var parentEmail sql.NullString
		var last, created any
		var groupIDsRaw string
		if err := rows.Scan(
			&id, &name, &platform, &typ, &status, &proxyID, &concurrency, &priority,
			&schedulable, &errorMessage, &rateLimitResetAt, &overloadUntil,
			&tempUnschedulableUntil, &tempUnschedulableReason,
			&quotaLimit, &quotaUsed, &quotaDailyLimit, &quotaDailyUsed, &quotaWeeklyLimit, &quotaWeeklyUsed,
			&safeUsageExtra, &safeCredentials, &parentEmail, &last, &created, &groupIDsRaw,
		); err != nil {
			response.Error(c, 500, "Unable to list private accounts")
			return
		}
		groupIDs := make([]int64, 0)
		for _, rawID := range strings.Split(groupIDsRaw, ",") {
			if rawID == "" {
				continue
			}
			groupID, parseErr := strconv.ParseInt(rawID, 10, 64)
			if parseErr == nil && groupID > 0 {
				groupIDs = append(groupIDs, groupID)
			}
		}
		var p any
		if proxyID.Valid {
			p = proxyID.Int64
		}
		item := map[string]any{
			"id": id, "name": name, "platform": platform, "type": typ, "status": status,
			"proxy_id": p, "group_ids": groupIDs, "concurrency": concurrency, "priority": priority,
			"schedulable":  schedulable,
			"last_used_at": last, "created_at": created,
		}
		if parentEmail.Valid && parentEmail.String != "" {
			item["parent_email"] = parentEmail.String
		}
		if errorMessage.Valid {
			item["error_message"] = errorMessage.String
		}
		if rateLimitResetAt != nil {
			item["rate_limit_reset_at"] = rateLimitResetAt
		}
		if overloadUntil != nil {
			item["overload_until"] = overloadUntil
		}
		if tempUnschedulableUntil != nil {
			item["temp_unschedulable_until"] = tempUnschedulableUntil
		}
		if tempUnschedulableReason.Valid {
			item["temp_unschedulable_reason"] = tempUnschedulableReason.String
		}
		for key, value := range map[string]sql.NullFloat64{
			"quota_limit": quotaLimit, "quota_used": quotaUsed,
			"quota_daily_limit": quotaDailyLimit, "quota_daily_used": quotaDailyUsed,
			"quota_weekly_limit": quotaWeeklyLimit, "quota_weekly_used": quotaWeeklyUsed,
		} {
			if value.Valid {
				item[key] = value.Float64
			}
		}
		if len(safeUsageExtra) > 0 {
			var usageExtra map[string]any
			if json.Unmarshal(safeUsageExtra, &usageExtra) == nil && len(usageExtra) > 0 {
				item["extra"] = usageExtra
			}
		}
		if len(safeCredentials) > 0 {
			var credentials map[string]any
			if json.Unmarshal(safeCredentials, &credentials) == nil && len(credentials) > 0 {
				item["credentials"] = credentials
			}
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		response.Error(c, 500, "Unable to list private accounts")
		return
	}
	respondPrivateList(c, items)
}

type privateAccountInput struct {
	Name               string         `json:"name"`
	Notes              *string        `json:"notes"`
	Platform           string         `json:"platform"`
	Type               string         `json:"type"`
	Credentials        map[string]any `json:"credentials"`
	Extra              map[string]any `json:"extra"`
	GroupIDs           []int64        `json:"group_ids"`
	ProxyID            *int64         `json:"proxy_id"`
	Concurrency        int            `json:"concurrency"`
	LoadFactor         *int           `json:"load_factor"`
	Priority           int            `json:"priority"`
	RateMultiplier     *float64       `json:"rate_multiplier"`
	ExpiresAt          *int64         `json:"expires_at"`
	AutoPauseOnExpired *bool          `json:"auto_pause_on_expired"`
}

func (h *PrivatePoolHandler) GetAccount(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, valid := pathID(c)
	if !valid {
		return
	}
	var name, platform, typ, status string
	var proxyID sql.NullInt64
	var groupIDs []int64
	err := h.db.QueryRowContext(c.Request.Context(), `SELECT name,platform,type,status,proxy_id
		FROM accounts WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL`, id, owner).
		Scan(&name, &platform, &typ, &status, &proxyID)
	if err != nil {
		response.Error(c, http.StatusNotFound, "Account not found")
		return
	}
	rows, err := h.db.QueryContext(c.Request.Context(),
		`SELECT ag.group_id FROM account_groups ag
		 JOIN groups g ON g.id=ag.group_id
		 WHERE ag.account_id=$1 AND g.owner_user_id=$2 AND g.deleted_at IS NULL ORDER BY ag.group_id`, id, owner)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to load account groups")
		return
	}
	defer func() { _ = rows.Close() }()
	groupIDs = make([]int64, 0)
	for rows.Next() {
		var groupID int64
		if err := rows.Scan(&groupID); err != nil {
			response.Error(c, http.StatusInternalServerError, "Unable to load account groups")
			return
		}
		groupIDs = append(groupIDs, groupID)
	}
	if rows.Err() != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to load account groups")
		return
	}
	var p any
	if proxyID.Valid {
		p = proxyID.Int64
	}
	response.Success(c, map[string]any{"id": id, "name": name, "platform": platform, "type": typ, "status": status, "proxy_id": p, "group_ids": groupIDs})
}

func (h *PrivatePoolHandler) SetAccountSchedulable(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, valid := pathID(c)
	if !valid {
		return
	}
	var in struct {
		Schedulable *bool `json:"schedulable"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.Schedulable == nil {
		response.BadRequest(c, "Invalid scheduling status")
		return
	}
	var exists bool
	if err := h.db.QueryRowContext(c.Request.Context(),
		`SELECT EXISTS(SELECT 1 FROM accounts WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL)`,
		id, owner,
	).Scan(&exists); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to check private account")
		return
	}
	if !exists {
		response.Error(c, http.StatusNotFound, "Account not found")
		return
	}
	if h.proxyTest == nil {
		response.Error(c, http.StatusInternalServerError, "Account scheduler is unavailable")
		return
	}
	account, err := h.proxyTest.SetAccountSchedulable(c.Request.Context(), id, *in.Schedulable)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if account == nil {
		response.Error(c, http.StatusInternalServerError, "Unable to update account scheduling")
		return
	}
	response.Success(c, map[string]any{"id": id, "schedulable": account.Schedulable})
}

// Group membership follows ownership. Platform compatibility is a scheduling
// decision, not a condition for assigning an account to a group.
func privatePoolOwnsAccountGroups(ctx context.Context, tx *sql.Tx, owner int64, groupIDs []int64) bool {
	for _, groupID := range groupIDs {
		var valid bool
		if groupID < 1 || tx.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM groups WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL)`,
			groupID, owner).Scan(&valid) != nil || !valid {
			return false
		}
	}
	return true
}

func (h *PrivatePoolHandler) CreateAccount(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in privateAccountInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid account")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Platform = strings.ToLower(strings.TrimSpace(in.Platform))
	in.Type = strings.ToLower(strings.TrimSpace(in.Type))
	validType := in.Type == service.AccountTypeAPIKey || in.Type == service.AccountTypeOAuth ||
		in.Type == service.AccountTypeSetupToken || in.Type == service.AccountTypeUpstream ||
		in.Type == service.AccountTypeBedrock || in.Type == service.AccountTypeServiceAccount
	if in.Name == "" || len(in.Name) > 100 || service.ValidateAccountPlatform(in.Platform) != nil || !validType ||
		len(in.Credentials) == 0 || len(in.GroupIDs) == 0 || in.ProxyID == nil || *in.ProxyID < 1 {
		response.BadRequest(c, "Invalid account fields")
		return
	}
	if containsPrivatePoolEndpointOverride(in.Credentials) || containsPrivatePoolEndpointOverride(in.Extra) {
		response.BadRequest(c, "Custom upstream endpoints are not allowed for private pool accounts")
		return
	}
	ctx := c.Request.Context()
	credentialsJSON, err := json.Marshal(in.Credentials)
	if err != nil {
		response.BadRequest(c, "Invalid account credentials")
		return
	}
	if in.Extra == nil {
		in.Extra = map[string]any{}
	}
	extraJSON, err := json.Marshal(in.Extra)
	if err != nil {
		response.BadRequest(c, "Invalid account settings")
		return
	}
	if in.Concurrency <= 0 {
		in.Concurrency = 3
	}
	if in.Priority == 0 {
		in.Priority = 50
	}
	rateMultiplier := 1.0
	if in.RateMultiplier != nil {
		rateMultiplier = *in.RateMultiplier
		if rateMultiplier < 0 || rateMultiplier > 10000 {
			response.BadRequest(c, "Invalid account rate multiplier")
			return
		}
	}
	autoPause := true
	if in.AutoPauseOnExpired != nil {
		autoPause = *in.AutoPauseOnExpired
	}
	var expiresAt any
	if in.ExpiresAt != nil && *in.ExpiresAt > 0 {
		expiresAt = time.Unix(*in.ExpiresAt, 0).UTC()
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to create account")
		return
	}
	defer func() { _ = tx.Rollback() }()
	if !privatePoolOwnsAccountGroups(ctx, tx, owner, in.GroupIDs) {
		response.BadRequest(c, "Account group is invalid")
		return
	}
	if in.ProxyID != nil {
		var valid bool
		if tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM proxies WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL)`,
			*in.ProxyID, owner).Scan(&valid) != nil || !valid {
			response.BadRequest(c, "Account proxy is invalid")
			return
		}
	}
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO accounts(
		owner_user_id,name,notes,platform,type,credentials,extra,status,proxy_id,
		concurrency,load_factor,priority,rate_multiplier,expires_at,auto_pause_on_expired,schedulable
	) VALUES($1,$2,$3,$4,$5,$6,$7,'active',$8,$9,$10,$11,$12,$13,$14,true) RETURNING id`,
		owner, in.Name, in.Notes, in.Platform, in.Type, credentialsJSON, extraJSON, in.ProxyID,
		in.Concurrency, in.LoadFactor, in.Priority, rateMultiplier, expiresAt, autoPause).Scan(&id)
	if err != nil {
		response.BadRequest(c, "Invalid account")
		return
	}
	for _, groupID := range in.GroupIDs {
		if _, err = tx.ExecContext(ctx, `INSERT INTO account_groups(account_id,group_id) VALUES($1,$2)`, id, groupID); err != nil {
			response.BadRequest(c, "Invalid account group")
			return
		}
	}
	if err = enqueuePrivatePoolRebuild(ctx, tx); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to schedule private account")
		return
	}
	if err = tx.Commit(); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to create account")
		return
	}
	response.Created(c, map[string]any{"id": id, "name": in.Name, "platform": in.Platform, "type": in.Type, "status": "active", "proxy_id": in.ProxyID, "group_ids": in.GroupIDs})
}

func containsPrivatePoolEndpointOverride(value any) bool {
	switch current := value.(type) {
	case map[string]any:
		for key, nested := range current {
			switch strings.ToLower(strings.TrimSpace(key)) {
			case "base_url", "api_base_urls", "custom_base_url", "api_endpoint", "endpoint", "server_url":
				return true
			}
			if containsPrivatePoolEndpointOverride(nested) {
				return true
			}
		}
	case []any:
		for _, nested := range current {
			if containsPrivatePoolEndpointOverride(nested) {
				return true
			}
		}
	}
	return false
}

func (h *PrivatePoolHandler) UpdateAccount(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, valid := pathID(c)
	if !valid {
		return
	}
	var in struct {
		Name     *string  `json:"name"`
		Status   *string  `json:"status"`
		Priority *int     `json:"priority"`
		GroupIDs *[]int64 `json:"group_ids"`
		ProxyID  *int64   `json:"proxy_id"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid account")
		return
	}
	if in.Name == nil && in.Status == nil && in.Priority == nil && in.GroupIDs == nil && in.ProxyID == nil {
		response.BadRequest(c, "No account fields supplied")
		return
	}
	if in.Name != nil {
		*in.Name = strings.TrimSpace(*in.Name)
		if *in.Name == "" || len(*in.Name) > 100 {
			response.BadRequest(c, "Invalid account name")
			return
		}
	}
	if in.Status != nil && *in.Status != "active" && *in.Status != "disabled" {
		response.BadRequest(c, "Invalid account status")
		return
	}
	if in.Priority != nil && (*in.Priority < 1 || *in.Priority > 9999) {
		response.BadRequest(c, "Invalid account priority")
		return
	}
	ctx := c.Request.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to update account")
		return
	}
	defer func() { _ = tx.Rollback() }()
	var lockedID int64
	if err = tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL FOR UPDATE`, id, owner).Scan(&lockedID); err != nil {
		response.Error(c, http.StatusNotFound, "Account not found")
		return
	}
	if in.ProxyID != nil && *in.ProxyID == 0 {
		response.BadRequest(c, "Private accounts must use an owned proxy")
		return
	}
	if in.ProxyID != nil {
		var valid bool
		if tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM proxies WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL)`, *in.ProxyID, owner).Scan(&valid) != nil || !valid {
			response.BadRequest(c, "Account proxy is invalid")
			return
		}
	}
	if in.GroupIDs != nil {
		if !privatePoolOwnsAccountGroups(ctx, tx, owner, *in.GroupIDs) {
			response.BadRequest(c, "Account group is invalid")
			return
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM account_groups WHERE account_id=$1`, id); err != nil {
			response.Error(c, http.StatusInternalServerError, "Unable to update account groups")
			return
		}
		for _, groupID := range *in.GroupIDs {
			if _, err = tx.ExecContext(ctx, `INSERT INTO account_groups(account_id,group_id) VALUES($1,$2)`, id, groupID); err != nil {
				response.Error(c, http.StatusInternalServerError, "Unable to update account groups")
				return
			}
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE accounts SET
		name=COALESCE($1,name), status=COALESCE($2,status), priority=COALESCE($3,priority),
		proxy_id=CASE WHEN $4 THEN $5 ELSE proxy_id END, updated_at=NOW()
		WHERE id=$6 AND owner_user_id=$7 AND deleted_at IS NULL`,
		in.Name, in.Status, in.Priority, in.ProxyID != nil, nullableID(in.ProxyID), id, owner)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to update account")
		return
	}
	if err = enqueuePrivatePoolRebuild(ctx, tx); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to schedule private account update")
		return
	}
	if err = tx.Commit(); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to update account")
		return
	}
	response.Success(c, map[string]any{"id": id, "updated": true})
}

func nullableID(id *int64) any {
	if id == nil || *id == 0 {
		return nil
	}
	return *id
}

func (h *PrivatePoolHandler) DeleteAccount(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, valid := pathID(c)
	if !valid {
		return
	}
	tx, err := h.db.BeginTx(c.Request.Context(), nil)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to delete account")
		return
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(c.Request.Context(), `UPDATE accounts SET deleted_at=NOW(),updated_at=NOW()
		WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL`, id, owner)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to delete account")
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		response.Error(c, http.StatusNotFound, "Account not found")
		return
	}
	if _, err = tx.ExecContext(c.Request.Context(), `DELETE FROM account_groups WHERE account_id=$1`, id); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to delete account")
		return
	}
	if err = enqueuePrivatePoolRebuild(c.Request.Context(), tx); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to schedule private account deletion")
		return
	}
	if err = tx.Commit(); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to delete account")
		return
	}
	response.Success(c, map[string]any{"deleted": true})
}

type privateProxyInput struct {
	Name         string  `json:"name"`
	Protocol     string  `json:"protocol"`
	Host         string  `json:"host"`
	Port         int     `json:"port"`
	Username     *string `json:"username"`
	Password     *string `json:"password"`
	Status       string  `json:"status"`
	ProxyGroupID *int64  `json:"proxy_group_id"`
	ExpiresAt    *string `json:"expires_at"`
}

func (h *PrivatePoolHandler) Proxies(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	rows, err := h.db.QueryContext(c.Request.Context(), `SELECT proxies.id,proxies.name,proxies.protocol,proxies.host,proxies.port,
		proxies.status,proxies.proxy_group_id,proxy_groups.name,proxies.expires_at,proxies.created_at,
		(proxies.mihomo_config IS NOT NULL),
		(SELECT count(*) FROM accounts a WHERE a.proxy_id=proxies.id AND a.owner_user_id=proxies.owner_user_id AND a.deleted_at IS NULL)
		FROM proxies LEFT JOIN proxy_groups ON proxy_groups.id=proxies.proxy_group_id AND proxy_groups.owner_user_id=proxies.owner_user_id
		WHERE proxies.owner_user_id=$1 AND proxies.deleted_at IS NULL ORDER BY proxies.id DESC`, owner)
	if err != nil {
		response.Error(c, 500, "Unable to list private proxies")
		return
	}
	defer func() { _ = rows.Close() }()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id int64
		var name, protocol, host, status string
		var port int
		var groupID sql.NullInt64
		var proxyGroupName sql.NullString
		var expires, created any
		var accountCount int64
		var managed bool
		if err := rows.Scan(&id, &name, &protocol, &host, &port, &status, &groupID, &proxyGroupName,
			&expires, &created, &managed, &accountCount); err != nil {
			response.Error(c, 500, "Unable to list private proxies")
			return
		}
		var gid any
		if groupID.Valid {
			gid = groupID.Int64
		}
		var groupName any
		if proxyGroupName.Valid {
			groupName = proxyGroupName.String
		}
		items = append(items, map[string]any{"id": id, "name": name, "protocol": protocol, "host": host, "port": port,
			"status":  status,
			"managed": managed, "proxy_group_id": gid, "proxy_group_name": groupName,
			"expires_at": expires, "created_at": created, "account_count": accountCount})
	}
	if rows.Err() != nil {
		response.Error(c, 500, "Unable to list private proxies")
		return
	}
	proxyIDs := make([]int64, 0, len(items))
	for _, item := range items {
		if id, ok := item["id"].(int64); ok {
			proxyIDs = append(proxyIDs, id)
		}
	}
	if latencyReader, ok := h.proxyTest.(interface {
		GetProxyLatencies(context.Context, []int64) (map[int64]*service.ProxyLatencyInfo, error)
	}); ok && len(proxyIDs) > 0 {
		if latencies, err := latencyReader.GetProxyLatencies(c.Request.Context(), proxyIDs); err == nil {
			for _, item := range items {
				id, ok := item["id"].(int64)
				if !ok {
					continue
				}
				info := latencies[id]
				if info == nil {
					continue
				}
				if info.Success {
					item["latency_status"] = "success"
				} else {
					item["latency_status"] = "failed"
				}
				item["latency_ms"] = info.LatencyMs
				item["latency_message"] = info.Message
				if !info.Success {
					item["latency_message"] = "Proxy test failed"
				}
				item["ip_address"] = info.IPAddress
				item["country"] = info.Country
				item["country_code"] = info.CountryCode
				item["region"] = info.Region
				item["city"] = info.City
				item["quality_status"] = info.QualityStatus
				item["quality_score"] = info.QualityScore
				item["quality_grade"] = info.QualityGrade
				item["quality_summary"] = info.QualitySummary
				item["quality_checked"] = info.QualityCheckedAt
				if !info.UpdatedAt.IsZero() {
					item["latency_checked_at"] = info.UpdatedAt
				}
			}
		}
	}
	respondPrivateList(c, items)
}

func (h *PrivatePoolHandler) CreateProxy(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in privateProxyInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid proxy")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Host = strings.TrimSpace(in.Host)
	in.Protocol = strings.ToLower(strings.TrimSpace(in.Protocol))
	if in.Name == "" || len(in.Name) > 100 || in.Host == "" || len(in.Host) > 255 || in.Port < 1 || in.Port > 65535 || !map[string]bool{"http": true, "https": true, "socks5": true}[in.Protocol] {
		response.BadRequest(c, "Invalid proxy fields")
		return
	}
	if !privatePoolProxyHostAllowed(c.Request.Context(), in.Host) {
		response.BadRequest(c, "Proxy host must resolve only to public IP addresses")
		return
	}
	status := in.Status
	if status == "" {
		status = "active"
	}
	if status != "active" && status != "disabled" {
		response.BadRequest(c, "Invalid status")
		return
	}
	if in.ProxyGroupID != nil {
		var valid bool
		if err := h.db.QueryRowContext(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM proxy_groups WHERE id=$1 AND owner_user_id=$2)`, *in.ProxyGroupID, owner).Scan(&valid); err != nil || !valid {
			response.Error(c, 404, "Proxy group not found")
			return
		}
	}
	var id int64
	err := h.db.QueryRowContext(c.Request.Context(), `INSERT INTO proxies(owner_user_id,name,protocol,host,port,username,password,status,proxy_group_id,expires_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`, owner, in.Name, in.Protocol, in.Host, in.Port, in.Username, in.Password, status, in.ProxyGroupID, in.ExpiresAt).Scan(&id)
	if err != nil {
		response.BadRequest(c, "Invalid proxy")
		return
	}
	if err = enqueuePrivatePoolRebuildDB(c.Request.Context(), h.db); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to schedule private proxy")
		return
	}
	response.Created(c, map[string]any{"id": id, "name": in.Name, "protocol": in.Protocol, "host": in.Host, "port": in.Port, "status": status})
}

func (h *PrivatePoolHandler) UpdateProxy(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, valid := pathID(c)
	if !valid {
		return
	}
	var in struct {
		Name         *string `json:"name"`
		Protocol     *string `json:"protocol"`
		Host         *string `json:"host"`
		Port         *int    `json:"port"`
		Username     *string `json:"username"`
		Password     *string `json:"password"`
		Status       *string `json:"status"`
		ProxyGroupID *int64  `json:"proxy_group_id"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid proxy")
		return
	}
	if in.Name == nil && in.Protocol == nil && in.Host == nil && in.Port == nil &&
		in.Username == nil && in.Password == nil && in.Status == nil && in.ProxyGroupID == nil {
		response.BadRequest(c, "No proxy fields supplied")
		return
	}
	if in.Name != nil {
		*in.Name = strings.TrimSpace(*in.Name)
		if *in.Name == "" || len(*in.Name) > 100 {
			response.BadRequest(c, "Invalid proxy name")
			return
		}
	}
	if in.Protocol != nil {
		*in.Protocol = strings.ToLower(strings.TrimSpace(*in.Protocol))
		if !map[string]bool{"http": true, "https": true, "socks5": true}[*in.Protocol] {
			response.BadRequest(c, "Invalid proxy protocol")
			return
		}
	}
	if in.Host != nil {
		*in.Host = strings.TrimSpace(*in.Host)
		if *in.Host == "" || len(*in.Host) > 255 {
			response.BadRequest(c, "Invalid proxy host")
			return
		}
		if !privatePoolProxyHostAllowed(c.Request.Context(), *in.Host) {
			response.BadRequest(c, "Proxy host must resolve only to public IP addresses")
			return
		}
	}
	if in.Port != nil && (*in.Port < 1 || *in.Port > 65535) {
		response.BadRequest(c, "Invalid proxy port")
		return
	}
	if in.Status != nil && *in.Status != "active" && *in.Status != "disabled" {
		response.BadRequest(c, "Invalid proxy status")
		return
	}
	ctx := c.Request.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to update proxy")
		return
	}
	defer func() { _ = tx.Rollback() }()
	var exists, managed bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM proxies WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL),
		COALESCE((SELECT mihomo_config IS NOT NULL FROM proxies WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL),FALSE)`,
		id, owner).Scan(&exists, &managed); err != nil || !exists {
		response.Error(c, http.StatusNotFound, "Proxy not found")
		return
	}
	if managed && (in.Protocol != nil || in.Host != nil || in.Port != nil || in.Username != nil || in.Password != nil) {
		response.BadRequest(c, "Managed subscription proxy settings can only be changed by importing an updated node")
		return
	}
	if in.ProxyGroupID != nil && *in.ProxyGroupID != 0 {
		var groupExists bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM proxy_groups WHERE id=$1 AND owner_user_id=$2)`, *in.ProxyGroupID, owner).Scan(&groupExists); err != nil || !groupExists {
			response.BadRequest(c, "Proxy group is invalid")
			return
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE proxies SET
		name=COALESCE($1,name), protocol=COALESCE($2,protocol), host=COALESCE($3,host),
		port=COALESCE($4,port), username=CASE WHEN $5 THEN $6 ELSE username END,
		password=CASE WHEN $7 THEN $8 ELSE password END, status=COALESCE($9,status),
		proxy_group_id=CASE WHEN $10 THEN $11 ELSE proxy_group_id END, updated_at=NOW()
		WHERE id=$12 AND owner_user_id=$13 AND deleted_at IS NULL`,
		in.Name, in.Protocol, in.Host, in.Port,
		in.Username != nil, nullableString(in.Username), in.Password != nil, nullableString(in.Password),
		in.Status, in.ProxyGroupID != nil, nullableID(in.ProxyGroupID), id, owner)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to update proxy")
		return
	}
	if err = enqueuePrivatePoolRebuild(c.Request.Context(), tx); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to schedule private proxy update")
		return
	}
	if err = tx.Commit(); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to update proxy")
		return
	}
	if managed {
		syncCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err = h.mihomo.Sync(syncCtx)
		cancel()
		if err != nil {
			response.ErrorWithDetails(c, http.StatusServiceUnavailable, "The built-in proxy core could not reload this node", "SUBSCRIPTION_RUNTIME_UNAVAILABLE", nil)
			return
		}
	}
	response.Success(c, map[string]any{"id": id, "updated": true})
}

func privatePoolProxyHostAllowed(_ context.Context, host string) bool {
	host = strings.TrimSpace(host)
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsGlobalUnicast() || urlvalidator.IsBlockedHost(host) {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		if urlvalidator.IsBlockedHost(ip4.String()) {
			return false
		}
		for _, block := range []string{
			"100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24",
			"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		} {
			_, network, _ := net.ParseCIDR(block)
			if network.Contains(ip4) {
				return false
			}
		}
	} else if ip6 := ip.To16(); ip6 != nil {
		_, documentation, _ := net.ParseCIDR("2001:db8::/32")
		if documentation.Contains(ip6) {
			return false
		}
	}
	// Only literal public IPs are accepted, so DNS rebinding cannot change the
	// destination between input validation and the outbound proxy connection.
	return true
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func (h *PrivatePoolHandler) ProxyGroups(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	rows, err := h.db.QueryContext(c.Request.Context(), `SELECT id,name,created_at,updated_at,
		(SELECT count(*) FROM proxies p WHERE p.proxy_group_id=proxy_groups.id AND p.owner_user_id=proxy_groups.owner_user_id AND p.deleted_at IS NULL)
		FROM proxy_groups WHERE owner_user_id=$1 ORDER BY id DESC`, owner)
	if err != nil {
		response.Error(c, 500, "Unable to list proxy groups")
		return
	}
	defer func() { _ = rows.Close() }()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id int64
		var name string
		var created, updated any
		var totalCount int64
		if err := rows.Scan(&id, &name, &created, &updated, &totalCount); err != nil {
			response.Error(c, 500, "Unable to list proxy groups")
			return
		}
		items = append(items, map[string]any{"id": id, "name": name, "created_at": created, "updated_at": updated, "total_count": totalCount})
	}
	if rows.Err() != nil {
		response.Error(c, 500, "Unable to list proxy groups")
		return
	}
	respondPrivateList(c, items)
}

func (h *PrivatePoolHandler) CreateProxyGroup(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid proxy group")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 100 {
		response.BadRequest(c, "Name is required")
		return
	}
	var id int64
	err := h.db.QueryRowContext(c.Request.Context(), `INSERT INTO proxy_groups(owner_user_id,name) VALUES($1,$2) RETURNING id`, owner, in.Name).Scan(&id)
	if err != nil {
		response.Error(c, 409, "Proxy group conflicts with an existing group")
		return
	}
	response.Created(c, map[string]any{"id": id, "name": in.Name})
}

func (h *PrivatePoolHandler) DeleteProxyGroup(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, valid := pathID(c)
	if !valid {
		return
	}
	res, err := h.db.ExecContext(c.Request.Context(), `DELETE FROM proxy_groups WHERE id=$1 AND owner_user_id=$2
		AND NOT EXISTS(SELECT 1 FROM proxies WHERE proxy_group_id=$1 AND deleted_at IS NULL)`, id, owner)
	if err != nil {
		response.Error(c, 500, "Unable to delete proxy group")
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		response.Error(c, 404, "Proxy group not found or still in use")
		return
	}
	response.Success(c, map[string]any{"deleted": true})
}

func (h *PrivatePoolHandler) DeleteProxy(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, valid := pathID(c)
	if !valid {
		return
	}
	res, err := h.db.ExecContext(c.Request.Context(), `UPDATE proxies SET deleted_at=NOW(),updated_at=NOW() WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL
		AND NOT EXISTS(SELECT 1 FROM accounts WHERE proxy_id=$1 AND deleted_at IS NULL)
		AND NOT EXISTS(SELECT 1 FROM proxies p WHERE p.backup_proxy_id=$1 AND p.deleted_at IS NULL)`, id, owner)
	if err != nil {
		response.Error(c, 500, "Unable to delete proxy")
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		response.Error(c, 404, "Proxy not found or still in use")
		return
	}
	if err := enqueuePrivatePoolRebuildDB(c.Request.Context(), h.db); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to schedule private proxy deletion")
		return
	}
	var managed bool
	if err := h.db.QueryRowContext(c.Request.Context(), `SELECT mihomo_config IS NOT NULL FROM proxies WHERE id=$1`, id).Scan(&managed); err == nil && managed {
		syncCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err = h.mihomo.Sync(syncCtx)
		cancel()
		if err != nil {
			response.ErrorWithDetails(c, http.StatusServiceUnavailable, "The built-in proxy core could not reload after deleting this node", "SUBSCRIPTION_RUNTIME_UNAVAILABLE", nil)
			return
		}
	}
	response.Success(c, map[string]any{"deleted": true})
}

func (h *PrivatePoolHandler) BatchGroupProxies(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var input struct {
		IDs          []int64 `json:"ids"`
		ProxyGroupID *int64  `json:"proxy_group_id"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid proxy selection")
		return
	}
	ids, valid := normalizePrivateProxyIDs(input.IDs, 5000)
	if !valid {
		response.BadRequest(c, "Select between 1 and 5000 proxies")
		return
	}
	ctx := c.Request.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to move private proxies")
		return
	}
	defer func() { _ = tx.Rollback() }()

	if input.ProxyGroupID != nil {
		var groupExists bool
		if err = tx.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM proxy_groups WHERE id=$1 AND owner_user_id=$2)`,
			*input.ProxyGroupID, owner).Scan(&groupExists); err != nil {
			response.Error(c, http.StatusInternalServerError, "Unable to check private proxy group")
			return
		}
		if !groupExists {
			response.Error(c, http.StatusNotFound, "Proxy group not found")
			return
		}
	}

	placeholders, idArgs := privateProxyIDPlaceholders(ids, 2)
	countArgs := append([]any{owner}, idArgs...)
	rows, err := tx.QueryContext(ctx,
		`SELECT id FROM proxies WHERE owner_user_id=$1 AND deleted_at IS NULL AND id IN (`+placeholders+`) FOR UPDATE`,
		countArgs...)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to check private proxies")
		return
	}
	ownedCount := 0
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			_ = rows.Close()
			response.Error(c, http.StatusInternalServerError, "Unable to check private proxies")
			return
		}
		ownedCount++
	}
	rowsErr := rows.Err()
	_ = rows.Close()
	if rowsErr != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to check private proxies")
		return
	}
	if ownedCount != len(ids) {
		response.Error(c, http.StatusNotFound, "One or more proxies were not found")
		return
	}

	updatePlaceholders, updateIDArgs := privateProxyIDPlaceholders(ids, 3)
	updateArgs := make([]any, 0, len(updateIDArgs)+2)
	updateArgs = append(updateArgs, input.ProxyGroupID, owner)
	updateArgs = append(updateArgs, updateIDArgs...)
	if _, err = tx.ExecContext(ctx,
		`UPDATE proxies SET proxy_group_id=$1,updated_at=NOW()
		 WHERE owner_user_id=$2 AND deleted_at IS NULL AND id IN (`+updatePlaceholders+`)`,
		updateArgs...); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to move private proxies")
		return
	}
	if err = enqueuePrivatePoolRebuild(ctx, tx); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to schedule private proxy update")
		return
	}
	if err = tx.Commit(); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to move private proxies")
		return
	}
	response.Success(c, map[string]any{"updated": len(ids)})
}

func (h *PrivatePoolHandler) BatchDeleteProxies(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var input struct {
		IDs []int64 `json:"ids"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid proxy selection")
		return
	}
	ids, valid := normalizePrivateProxyIDs(input.IDs, 5000)
	if !valid {
		response.BadRequest(c, "Select between 1 and 5000 proxies")
		return
	}
	ctx := c.Request.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to delete private proxies")
		return
	}
	defer func() { _ = tx.Rollback() }()

	deletedIDs := make([]int64, 0, len(ids))
	skipped := make([]map[string]any, 0)
	hasManagedProxy := false
	for _, id := range ids {
		var managed bool
		if err = tx.QueryRowContext(ctx,
			`SELECT mihomo_config IS NOT NULL FROM proxies WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL FOR UPDATE`,
			id, owner).Scan(&managed); errors.Is(err, sql.ErrNoRows) {
			skipped = append(skipped, map[string]any{"id": id, "reason": "not_found"})
			continue
		} else if err != nil {
			response.Error(c, http.StatusInternalServerError, "Unable to check private proxies")
			return
		}
		result, updateErr := tx.ExecContext(ctx,
			`UPDATE proxies SET deleted_at=NOW(),updated_at=NOW()
			 WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL
			 AND NOT EXISTS(SELECT 1 FROM accounts WHERE proxy_id=$1 AND deleted_at IS NULL)
			 AND NOT EXISTS(SELECT 1 FROM proxies p WHERE p.backup_proxy_id=$1 AND p.deleted_at IS NULL)`,
			id, owner)
		if updateErr != nil {
			response.Error(c, http.StatusInternalServerError, "Unable to delete private proxies")
			return
		}
		affected, rowsErr := result.RowsAffected()
		if rowsErr != nil {
			response.Error(c, http.StatusInternalServerError, "Unable to delete private proxies")
			return
		}
		if affected == 0 {
			skipped = append(skipped, map[string]any{"id": id, "reason": "in_use"})
			continue
		}
		deletedIDs = append(deletedIDs, id)
		hasManagedProxy = hasManagedProxy || managed
	}
	if len(deletedIDs) > 0 {
		if err = enqueuePrivatePoolRebuild(ctx, tx); err != nil {
			response.Error(c, http.StatusInternalServerError, "Unable to schedule private proxy deletion")
			return
		}
	}
	if err = tx.Commit(); err != nil {
		response.Error(c, http.StatusInternalServerError, "Unable to delete private proxies")
		return
	}
	if hasManagedProxy {
		syncCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err = h.mihomo.Sync(syncCtx)
		cancel()
		if err != nil {
			response.ErrorWithDetails(c, http.StatusServiceUnavailable, "The built-in proxy core could not reload after deleting these nodes", "SUBSCRIPTION_RUNTIME_UNAVAILABLE", nil)
			return
		}
	}
	response.Success(c, map[string]any{"deleted_ids": deletedIDs, "skipped": skipped})
}

func normalizePrivateProxyIDs(ids []int64, max int) ([]int64, bool) {
	unique := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id < 1 {
			return nil, false
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 || len(unique) > max {
		return nil, false
	}
	return unique, true
}

func privateProxyIDPlaceholders(ids []int64, first int) (string, []any) {
	parts := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		parts[i] = "$" + strconv.Itoa(first+i)
		args[i] = id
	}
	return strings.Join(parts, ","), args
}

func (h *PrivatePoolHandler) Summary(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var groups, accounts, proxies, available, abnormal int64
	err := h.db.QueryRowContext(c.Request.Context(), `SELECT
		(SELECT count(*) FROM groups WHERE owner_user_id=$1 AND deleted_at IS NULL),
		(SELECT count(*) FROM accounts WHERE owner_user_id=$1 AND deleted_at IS NULL),
		(SELECT count(*) FROM proxies WHERE owner_user_id=$1 AND deleted_at IS NULL),
		(SELECT count(*) FROM accounts WHERE owner_user_id=$1 AND deleted_at IS NULL AND status='active' AND schedulable=TRUE),
		(SELECT count(*) FROM accounts WHERE owner_user_id=$1 AND deleted_at IS NULL AND (status <> 'active' OR schedulable=FALSE))`,
		owner).Scan(&groups, &accounts, &proxies, &available, &abnormal)
	if err != nil {
		response.Error(c, 500, "Unable to load private pool summary")
		return
	}
	response.Success(c, map[string]any{
		"groups": groups, "accounts": accounts, "proxies": proxies,
		"available_accounts": available, "abnormal_accounts": abnormal,
		"limits":    map[string]any{"groups": nil, "accounts": nil, "proxies": nil},
		"platforms": []string{"anthropic", "openai", "gemini", "antigravity", "grok", "agnes", "deepseek", "kimi", "nvidia", "tokenrhythm", "tierflow", "senseaudio", "zhipu", "chatanywhere", "glm", "modelscope", "dashscope", "minimax", "volcengine", "sensenova", "opencode_go", "typesafe", "command_code", "cline", "ollama_cloud"},
	})
}

func pathID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		response.BadRequest(c, "Invalid ID")
		return 0, false
	}
	return id, true
}

func enqueuePrivatePoolRebuild(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO scheduler_outbox(event_type) VALUES($1)`,
		service.SchedulerOutboxEventFullRebuild,
	)
	return err
}

func enqueuePrivatePoolRebuildDB(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx,
		`INSERT INTO scheduler_outbox(event_type) VALUES($1)`,
		service.SchedulerOutboxEventFullRebuild,
	)
	return err
}

func respondPrivateList(c *gin.Context, items []map[string]any) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 {
		page = 1
	}
	pageSize, err := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if err != nil || pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	total := len(items)
	pages := (total + pageSize - 1) / pageSize
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	response.Success(c, map[string]any{
		"items": items[start:end], "total": total, "page": page,
		"page_size": pageSize, "pages": pages,
	})
}
