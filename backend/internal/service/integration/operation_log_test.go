package integration

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/router"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/servicetest"

	"gorm.io/gorm"
)

func TestOperationLogsMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	logging.Init("error")
	cfg := &config.Config{JWTSecret: "log-test-only", JWTAccessExpiry: time.Hour, JWTRefreshExpiry: time.Hour, TrustRealIP: true}
	repos := repository.New(tx)
	svc := service.New(repos, cfg)
	engine := router.Setup(tx, cfg)
	if err := tx.Exec("DELETE FROM operation_logs").Error; err != nil {
		t.Fatal(err)
	}
	user, err := svc.User.Create("log-check", "test-secret", "测试人员", "admin")
	if err != nil {
		t.Fatal(err)
	}

	const path = "/admin/operation-logs"
	request := func(method, url, body, token string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+url, strings.NewReader(body))
		req.RemoteAddr = "172.20.0.2:55123"
		req.Header.Set("X-Real-IP", "2001:db8::4")
		req.Header.Set("X-Forwarded-For", "192.0.2.254")
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0) Chrome/121.0 Edg/121.0")
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: got %d want %d: %s", method, url, w.Code, status, w.Body.String())
		}
		return w.Body.String()
	}
	request("GET", path, "", "", 401)
	request("POST", "/auth/login", `{"username":"missing","password":"test-secret"}`, "", 401)
	var login struct {
		Data struct {
			Token string `json:"access_token"`
		}
	}
	if err := json.Unmarshal([]byte(request("POST", "/auth/login", `{"username":"log-check","password":"test-secret"}`, "", 200)), &login); err != nil || login.Data.Token == "" {
		t.Fatal("登录异常", err)
	}
	token := login.Data.Token
	request("PUT", "/admin/site-config", `{"revision":0,"notification_email":"private@example.com"}`, token, 200)
	request("PUT", "/admin/site-config", `{"revision":0,"site_name":"冲突"}`, token, 409)
	request("DELETE", "/admin/projects/27", "", "", 401)
	request("PUT", "/admin/ai-policies/42/draft", "{}", "", 401)
	request("POST", "/admin/seo-workbench/check", "{}", "", 401)
	request("POST", "/admin/faqs", `{"question":"操作测试","answer":"private-answer","is_global":true}`, token, 201)
	request("GET", path+"?per_page=0", "", "", 401)
	request("GET", path+"?per_page=101", "", token, 400)
	request("GET", path+"?from=invalid", "", token, 400)
	request("GET", path+"?from=2026-01-02T00:00:00Z&to=2026-01-01T00:00:00Z", "", token, 400)
	list := func(filter string, want int) []dto.OperationLogItem {
		t.Helper()
		body := request("GET", path+filter, "", token, 200)
		var out struct {
			Data       []dto.OperationLogItem
			Pagination dto.Pagination
		}
		if err := json.Unmarshal([]byte(body), &out); err != nil || out.Pagination.Total != int64(want) || out.Data == nil {
			t.Fatal(body, err)
		}
		for _, secret := range []string{"test-secret", "private", "revision", "details", "access_token", "192.0.2.254", "Mozilla"} {
			if strings.Contains(body, secret) {
				t.Fatal("日志泄漏", secret)
			}
		}
		return out.Data
	}
	rows := list("", 6)
	if len(rows) != 6 || rows[0].Object != "操作测试" || rows[0].TargetID == nil || rows[0].Action != "create" || rows[0].Client != "Windows / Edge" || rows[0].IP != "2001:db8::4" || rows[5].OperatorID != nil || rows[5].Object != "missing" || rows[4].OperatorID == nil || *rows[4].OperatorID != user.ID {
		t.Fatal(rows)
	}
	if second := list("?per_page=1&page=2", 6); len(second) != 1 || second[0].ID != rows[1].ID {
		t.Fatal(second)
	}
	list("?operator=LOG-CHECK&module=site_settings&result=failed&action=update", 1)
	list("?keyword=27&module=projects&result=failed", 1)
	list("?keyword=操作", 1)
	list("?keyword=2001:db8", 6)
	list("?from=2000-01-01T00:00:00Z&to=2001-01-01T00:00:00Z", 0)
	if err := tx.Exec(`INSERT INTO operation_logs(action,target,details,created_at) VALUES
        ('update','site_settings','{"fields":["private"],"revision":2}',NOW()),
        ('update','site_settings',NULL,NOW()-INTERVAL 4 MONTH)`).Error; err != nil {
		t.Fatal(err)
	}
	list("?module=site_settings&result=success", 2)
	if err := repos.RBAC.ReplaceUserPermissionOverrides(user.ID, []repository.PermissionOverrideInput{{PermissionCode: "operation_logs:read", Effect: "deny"}, {PermissionCode: "projects:write", Effect: "deny"}}); err != nil {
		t.Fatal(err)
	}
	request("GET", path, "", token, 403)
	request("DELETE", "/admin/projects/27", "", token, 403)
	var denied model.OperationLog
	if err := tx.Last(&denied).Error; err != nil || denied.Details.Result != "failed" || denied.Details.Operator != "log-check" || denied.Target != "projects" {
		t.Fatal(denied, err)
	}

	// 日志表写入失败时，正常设置修改仍成功，过期修订仍报冲突。
	attempts := 0
	if err := tx.Callback().Create().Before("gorm:create").Register("test:fail_log", func(q *gorm.DB) {
		if q.Statement.Table == "operation_logs" {
			attempts++
			q.AddError(errors.New("日志不可用"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer tx.Callback().Create().Remove("test:fail_log")
	request("PUT", "/admin/site-config", `{"revision":1,"site_name":"新站名"}`, token, 200)
	request("PUT", "/admin/site-config", `{"revision":1,"site_name":"旧站名"}`, token, 409)
	saved, err := svc.Site.GetSiteConfig()
	if err != nil || attempts != 2 || saved.Revision != 2 || saved.SiteName != "新站名" {
		t.Fatal("业务保存或日志隔离失败", attempts, err)
	}
}

func TestOperationLogRetentionMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	if err := tx.Exec("DELETE FROM operation_logs").Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec(`INSERT INTO operation_logs(action,created_at) VALUES
        ('expired','2024-02-29 09:59:59'),('expired','2024-01-01 00:00:00'),
        ('boundary','2024-02-29 10:00:00'),('recent','2024-03-01 00:00:00')`).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Date(2024, 5, 31, 10, 0, 0, 0, time.UTC)
	for _, want := range []int64{1, 1, 0} {
		n, err := repository.New(tx).OperationLogs.DeleteExpired(t.Context(), now, 1)
		if err != nil || n != want {
			t.Fatal(n, err)
		}
	}
	var actions []string
	if err := tx.Table("operation_logs").Order("id").Pluck("action", &actions).Error; err != nil || strings.Join(actions, ",") != "boundary,recent" {
		t.Fatal(actions, err)
	}
}
