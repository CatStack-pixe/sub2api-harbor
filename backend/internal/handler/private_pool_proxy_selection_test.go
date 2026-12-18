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
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT EXISTS(SELECT 1 FROM groups WHERE id=$1 AND owner_user_id=$2 AND platform=$3 AND deleted_at IS NULL)`)).
		WithArgs(int64(5), int64(41), "openai").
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
