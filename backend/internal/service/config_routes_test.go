package service_test

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/database"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/router"
	"mygo-immigration/backend/internal/testdb"
)

// 使用 service 包独占的测试库，让路由、用户级拒绝、持久化与事务在同一用例中执行。
func TestConfigRoutesMySQL(t *testing.T) {
	db := testdb.Open(t, testdb.Service)
	if err := database.RunMigrations(db, filepath.Join("..", "..", "database", "migrations")); err != nil {
		t.Fatal(err)
	}
	logging.Init("error")
	tx := db.Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repos := repository.New(tx)
	cfg := &config.Config{JWTSecret: "config-test-only"}
	engine := router.Setup(tx, cfg)
	user := func(name string, permissions ...string) string {
		t.Helper()
		role := model.Role{Code: "test-" + name, Name: name, Status: 1}
		if err := tx.Create(&role).Error; err != nil {
			t.Fatal(err)
		}
		if err := repos.RBAC.ReplaceRolePermissions(role.ID, permissions); err != nil {
			t.Fatal(err)
		}
		u := model.User{Username: role.Code, Role: role.Code, Status: 1}
		if err := tx.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		if name == "denied" {
			err := repos.RBAC.ReplaceUserPermissionOverrides(u.ID, []repository.PermissionOverrideInput{{PermissionCode: "homepage:write", Effect: "deny"}})
			if err != nil {
				t.Fatal(err)
			}
		}
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, model.JWTClaims{UserID: u.ID, Username: u.Username, Role: u.Role}).SignedString([]byte(cfg.JWTSecret))
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	request := func(token, path, body string, want int) string {
		t.Helper()
		method := "PUT"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d, %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	const home, site, policy = "admin/home-config", "admin/site-config", "admin/ai-writing/knowledge/settings"
	const legal = `{"hero_slides":[{"title":"old"}]}`
	const website = `{"revision":0,"site_name":"first","notification_email":"private@example.com"}`
	const monitor = `{"revision":0,"source_urls":[],"source_prefixes":[],"auto_review":false,"monitor_enabled":false,"model_daily_limit":0,"embed_model":""}`
	editor := user("homepage", "homepage:write")
	web := user("site", "settings:write")
	manage := []string{"ai:manage", "ai:policy", "ai:policy-publish"}
	ai := user("policy", manage...)
	request("", home, legal, 401)
	request(user("denied", "homepage:write"), home, legal, 403)
	request(web, home, legal, 403)
	request(ai, home, legal, 403)
	request(editor, site, website, 403)
	request(editor, policy, monitor, 403)
	request(web, policy, monitor, 403)
	request(ai, site, website, 403)
	for i, code := range []string{"manage", "policy", "publish"} {
		partial := user("no-"+code, manage[(i+1)%3], manage[(i+2)%3])
		request(partial, policy, monitor, 403)
	}
	request(editor, home, legal, 200)
	request(web, site, website, 200)
	request(ai, policy, monitor, 200)
	snapshot := func() string {
		t.Helper()
		var rows []model.HomeConfig
		if err := tx.Order("id").Find(&rows).Error; err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	before := snapshot()
	for _, payload := range []string{
		`{"site":{}}`, `{"SITE":{}}`, `{"ai_policy_settings":{}}`, `{"unknown":{}}`, `{"Hero_Slides":[]}`,
		`{"hero_slides":[],"site":{}}`, `{"hero_slides":[],"ai_policy_settings":{}}`,
		`{"hero_slides":[],"hero_slides":[]}`, `{"hero_slides":[]}{}`, `{"hero_slides":[],"advantage_items":[null]}`,
	} {
		request(editor, home, payload, 400)
	}
	request(web, site, `{"site_name":"old"}`, 400)
	request(web, site, `{"revision":null}`, 400)
	request(web, site, `{"revision":1,"notification_email":"invalid"}`, 400)
	request(web, site, website, 409)
	if got := snapshot(); got != before {
		t.Fatal("被拒绝的请求改变了配置或操作记录")
	}
	reader := user("reader", "settings:read")
	admin := request(reader, site, "", 200)
	if !strings.Contains(admin, `"revision":1`) || !strings.Contains(admin, "private@example.com") {
		t.Fatal(admin)
	}
	for _, path := range []string{"home-config", "site-config"} {
		body := request("", path, "", 200)
		for _, key := range []string{"private@example.com", "notification_email", "updated_by", "revision", "model_daily_limit"} {
			if strings.Contains(body, key) {
				t.Fatalf("%s leaked %s", path, key)
			}
		}
	}
	// 第二个区块失败时，第一个区块的更新也应回滚。
	var writes []string
	if err := db.Callback().Create().Before("gorm:create").Register("test:fail_section", func(q *gorm.DB) {
		if row, ok := q.Statement.Dest.(*model.HomeConfig); ok {
			writes = append(writes, row.ConfigKey)
			if len(writes) == 2 {
				q.AddError(errors.New("injected storage error"))
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	const advantages = `{"advantage_section":{"section_title":"new"},"advantage_items":[]}`
	body := request(editor, home, advantages, 500)
	if strings.Contains(body, "injected") || strings.Join(writes, ",") != "advantage_items,advantage_section" || snapshot() != before {
		t.Fatal("故障回滚或顺序异常", writes, body)
	}
	request(editor, home, advantages, 200)
	if err := db.Callback().Query().Before("gorm:query").Register("test:read_failure", func(q *gorm.DB) {
		if q.Statement.Table == "home_configs" {
			q.AddError(errors.New("injected storage error"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	request(reader, site, "", 500)
	request("", "site-config", "", 500)
	request(web, site, `{"revision":1,"site_name":"bad"}`, 500)
	request(editor, home, `{"project_showcase":{"featured_project_ids":[9999999]}}`, 400)
}
