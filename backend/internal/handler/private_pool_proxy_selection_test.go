package handler

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

func privatePoolProxySelectionRouter(db *sql.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	h := &PrivatePoolHandler{db: db}
	router.GET("/proxies", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 41})
		h.Proxies(c)
	})
	router.POST("/accounts", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 41})
		h.CreateAccount(c)
	})
	router.PATCH("/accounts/:id", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 41})
		h.UpdateAccount(c)
	})
	return router
}

func TestPrivatePoolProxyListIsOwnerScopedAndOmitsCredentials(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT private_pool_enabled FROM users WHERE id=$1 AND deleted_at IS NULL`)).
		WithArgs(int64(41)).
		WillReturnRows(sqlmock.NewRows([]string{"private_pool_enabled"}).AddRow(true))
	mock.ExpectQuery(`SELECT proxies\.id,proxies\.name,proxies\.protocol,proxies\.host,proxies\.port,`).
		WithArgs(int64(41)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "protocol", "host", "port", "status", "proxy_group_id", "group_name",
			"expires_at", "created_at", "managed", "account_count",
		}).AddRow(int64(17), "my proxy", "socks5", "proxy.example", 1080, "active", nil, nil, nil, nil, false, int64(0)))

	recorder := httptest.NewRecorder()
	privatePoolProxySelectionRouter(db).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/proxies", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	data, ok := payload["data"].(map[string]any)
	if !ok {
		t.Fatalf("response data has unexpected shape: %#v", payload["data"])
	}
	items, ok := data["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("items = %#v, want one owner-scoped proxy", data["items"])
	}
	item, ok := items[0].(map[string]any)
	if !ok || item["id"] != float64(17) {
		t.Fatalf("proxy item = %#v", items[0])
	}
	if item["status"] != "active" {
		t.Errorf("proxy status = %#v, want active so the account picker can include it", item["status"])
	}
	for _, key := range []string{"username", "password", "mihomo_config"} {
		if _, exists := item[key]; exists {
			t.Errorf("proxy list exposed sensitive field %q", key)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPrivatePoolCreateAccountRejectsAnotherOwnersProxy(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT private_pool_enabled FROM users WHERE id=$1 AND deleted_at IS NULL`)).
		WithArgs(int64(41)).
		WillReturnRows(sqlmock.NewRows([]string{"private_pool_enabled"}).AddRow(true))
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT EXISTS(SELECT 1 FROM groups WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL)`)).
		WithArgs(int64(5), int64(41)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT EXISTS(SELECT 1 FROM proxies WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL)`)).
		WithArgs(int64(99), int64(41)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectRollback()

	body := []byte(`{"name":"account","platform":"openai","type":"apikey","credentials":{"api_key":"secret"},"group_ids":[5],"proxy_id":99}`)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/accounts", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	privatePoolProxySelectionRouter(db).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s; want foreign proxy rejected", recorder.Code, recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPrivatePoolAccountGroupMembership(t *testing.T) {
	for _, tc := range []struct {
		name   string
		method string
		owned  bool
	}{
		{"create across platforms", http.MethodPost, true},
		{"update across platforms", http.MethodPatch, true},
		{"create with inaccessible group", http.MethodPost, false},
		{"update with inaccessible group preserves bindings", http.MethodPatch, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = db.Close() }()

			mock.ExpectQuery(regexp.QuoteMeta(`SELECT private_pool_enabled FROM users WHERE id=$1 AND deleted_at IS NULL`)).
				WithArgs(int64(41)).WillReturnRows(sqlmock.NewRows([]string{"private_pool_enabled"}).AddRow(true))
			mock.ExpectBegin()
			path := "/accounts"
			body := `{"name":"OpenAI","platform":"openai","type":"apikey","credentials":{"api_key":"test"},"group_ids":[5],"proxy_id":17}`
			want := http.StatusCreated
			if tc.method == http.MethodPatch {
				path = "/accounts/7"
				body = `{"group_ids":[5]}`
				want = http.StatusOK
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM accounts WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL FOR UPDATE`)).
					WithArgs(int64(7), int64(41)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
			}
			// The lookup must check ownership and soft deletion without requiring
			// the DeepSeek group's platform to match the OpenAI account.
			mock.ExpectQuery(regexp.QuoteMeta(`SELECT EXISTS(SELECT 1 FROM groups WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL)`)).
				WithArgs(int64(5), int64(41)).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(tc.owned))
			if !tc.owned {
				want = http.StatusBadRequest
				mock.ExpectRollback()
			} else {
				if tc.method == http.MethodPost {
					mock.ExpectQuery(regexp.QuoteMeta(`SELECT EXISTS(SELECT 1 FROM proxies WHERE id=$1 AND owner_user_id=$2 AND deleted_at IS NULL)`)).
						WithArgs(int64(17), int64(41)).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
					mock.ExpectQuery(`INSERT INTO accounts\(`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
				} else {
					mock.ExpectExec(`DELETE FROM account_groups WHERE account_id=`).
						WithArgs(int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
				}
				mock.ExpectExec(`INSERT INTO account_groups`).WithArgs(int64(7), int64(5)).WillReturnResult(sqlmock.NewResult(0, 1))
				if tc.method == http.MethodPatch {
					mock.ExpectExec(`UPDATE accounts SET`).WillReturnResult(sqlmock.NewResult(0, 1))
				}
				mock.ExpectExec(`INSERT INTO scheduler_outbox`).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			}

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(tc.method, path, bytes.NewBufferString(body))
			request.Header.Set("Content-Type", "application/json")
			privatePoolProxySelectionRouter(db).ServeHTTP(recorder, request)
			if recorder.Code != want {
				t.Errorf("status = %d, want %d, body = %s", recorder.Code, want, recorder.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
