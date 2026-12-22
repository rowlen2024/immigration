package service_test

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http/httptest"
	"path/filepath"
	"slices"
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
	cfg := &config.Config{
		JWTSecret: "config-test-only",
	}
	engine := router.Setup(tx, cfg)
	userIDs := make(map[string]uint64)
	// user 用独立角色构造测试账号，每次请求均从数据库加载当前权限。
	user := func(name string, permissions ...string) string {
		t.Helper()
		role := model.Role{
			Code:   "test-" + name,
			Name:   name,
			Status: 1,
		}
		if err := tx.Create(&role).Error; err != nil {
			t.Fatal(err)
		}
		if err := repos.RBAC.ReplaceRolePermissions(role.ID, permissions); err != nil {
			t.Fatal(err)
		}
		u := model.User{
			Username: role.Code,
			Role:     role.Code,
			Status:   1,
		}
		if err := tx.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		if name == "denied" {
			err := repos.RBAC.ReplaceUserPermissionOverrides(u.ID, []repository.PermissionOverrideInput{{
				PermissionCode: "homepage:write",
				Effect:         "deny",
			}})
			if err != nil {
				t.Fatal(err)
			}
		}
		userIDs[name] = u.ID
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, model.JWTClaims{
			UserID:   u.ID,
			Username: u.Username,
			Role:     u.Role,
		}).SignedString([]byte(cfg.JWTSecret))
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
		if want == 500 && w.Header().Get("X-Public-Version") != "" {
			t.Fatal("错误响应仍返回了公开版本", path)
		}
		if want == 200 && (path == "home-config" || path == "site-config") {
			key := "public:site-config"
			if path == "home-config" {
				key = "public:home"
			}
			versions := httptest.NewRecorder()
			engine.ServeHTTP(versions, httptest.NewRequest("GET", "/api/v1/public-versions?keys="+key, nil))
			var payload struct {
				// Data 保存本次刷新查询返回的版本。
				Data map[string]string `json:"data"`
			}
			version := w.Header().Get("X-Public-Version")
			if json.Unmarshal(versions.Body.Bytes(), &payload) != nil || version == "" || payload.Data[key] != version {
				t.Fatalf("%s 的内容快照和公开版本不一致 %s %s", key, version, versions.Body)
			}
		}
		return w.Body.String()
	}
	const home, site, policy = "admin/home-config", "admin/site-config", "admin/ai-writing/knowledge/settings"
	const legal = `{"hero_slides":[{"title":"old"}]}`
	const website = `{"revision":0,"site_name":"first"}`
	const monitor = `{"revision":0,"source_urls":[],"source_prefixes":[],"auto_review":false,"monitor_enabled":false,"model_daily_limit":0,"embed_model":""}`
	editor := user("homepage", "homepage:write")
	web := user("site", "settings:write")
	manage := []string{"ai:manage", "ai:policy", "ai:policy-publish"}
	ai := user("policy", manage...)
	request("", home, legal, 401)
	request("", site, "", 401)
	request("", site, website, 401)
	request(user("denied", "homepage:write"), home, legal, 403)
	request(web, home, legal, 403)
	request(web, site, "", 403)
	request(ai, home, legal, 403)
	request(editor, site, website, 403)
	request(editor, policy, monitor, 403)
	request(web, policy, monitor, 403)
	request(ai, site, website, 403)
	for i, code := range []string{"manage", "policy", "publish"} {
		partial := user("no-"+code, manage[(i+1)%3], manage[(i+2)%3])
		request(partial, policy, "", 403)
		request(partial, policy, monitor, 403)
	}
	request(editor, home, legal, 200)
	request(web, site, website, 200)
	request(ai, policy, monitor, 200)
	request(ai, policy, "", 200)
	// readSite 用响应键集合核对可见范围，空字符串同样视为已返回该字段。
	readSite := func(token, expected string) map[string]json.RawMessage {
		t.Helper()
		var reply struct {
			// Data 为后台网站配置的实际投影。
			Data map[string]json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal([]byte(request(token, site, "", 200)), &reply); err != nil {
			t.Fatal(err)
		}
		want := strings.Fields(expected + " revision")
		slices.Sort(want)
		if got := slices.Sorted(maps.Keys(reply.Data)); !slices.Equal(got, want) {
			t.Fatalf("可见配置字段为 %v，应为 %v", got, want)
		}
		return reply.Data
	}
	// 每个账号仅持有一个分组，写入时不能清空其他组或同组未提交字段。
	reader := user("reader", "settings:read")
	notify := user("notify", "notification:read", "notification:write")
	integration := user("integration", "integration:read", "integration:write")
	canonical := user("canonical", "canonical:read", "canonical:write")
	seo := user("seo", "seo:read", "seo:write")
	request(notify, site, `{"revision":1,"notification_email":"private@example.com"}`, 200)
	request(integration, site, `{"revision":2,"ga_tracking_id":"G-123ABC","baidu_tongji_id":"a12","custom_head_code":"demo-head","custom_body_code":"demo-body"}`, 200)
	for _, invalid := range []string{"https://a.test/sub", "https://a.test:99999", "https://user@a.test", "https://a.test?x", "https://a.test#", "ftp://a.test", " https://a.test"} {
		request(canonical, site, `{"revision":3,"canonical_base":"`+invalid+`"}`, 400)
	}
	request(canonical, site, `{"revision":3,"canonical_base":"https://example.com"}`, 200)
	request(seo, site, `{"revision":4,"organization_name":"演示机构","same_as":["https://example.com/profile"]}`, 200)
	request(seo, site, `{"revision":5,"seo_title":"标题"}`, 200)
	// baseFields 是基础信息授权可读的完整字段集。
	const baseFields = "site_name site_logo site_favicon hero_title contact_phone contact_phone_2 contact_email contact_address contact_wechat contact_wechat_mp contact_wechat_video copyright_text icp_number footer_tagline"
	// seoFields 是搜索与机构信息授权可读的完整字段集。
	const seoFields = "seo_title seo_description seo_keywords og_image organization_name organization_description organization_logo organization_url same_as"
	// scriptFields 是统计和脚本授权可读的完整字段集。
	const scriptFields = "ga_tracking_id baidu_tongji_id custom_head_code custom_body_code"
	if base := readSite(reader, baseFields); string(base["site_name"]) != `"first"` || string(base["revision"]) != "6" {
		t.Fatal("跨组写入影响了基础资料", base)
	}
	if values := readSite(notify, "notification_email"); string(values["notification_email"]) != `"private@example.com"` {
		t.Fatal("通知邮箱被覆盖")
	}
	if values := readSite(integration, scriptFields); string(values["custom_head_code"]) != `"demo-head"` || string(values["ga_tracking_id"]) != `"G-123ABC"` {
		t.Fatal("统计或脚本被覆盖")
	}
	if values := readSite(canonical, "canonical_base"); string(values["canonical_base"]) != `"https://example.com"` {
		t.Fatal("规范域名被覆盖")
	}
	if values := readSite(seo, seoFields); string(values["seo_title"]) != `"标题"` || string(values["same_as"]) != `["https://example.com/profile"]` {
		t.Fatal("同组未提交字段被覆盖")
	}
	owner := user("owner", "settings:read", "settings:write", "seo:read", "seo:write", "canonical:read", "canonical:write",
		"integration:read", "integration:write", "notification:read", "notification:write")
	full := readSite(owner, baseFields+" "+seoFields+" "+scriptFields+" canonical_base notification_email")
	full["site_name"] = json.RawMessage(`"全量修改"`)
	legacy, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	request(owner, site, string(legacy), 200)
	// 全量提交只改了站名，审计不能把未变更的敏感字段记为已修改。
	var audit model.OperationLog
	if err := tx.Where("operator_id = ? AND target = ?", userIDs["owner"], "site_settings").Last(&audit).Error; err != nil {
		t.Fatal(err)
	}
	var details map[string]json.RawMessage
	if json.Unmarshal(audit.Details, &details) != nil || len(details) != 2 ||
		string(details["revision"]) != "7" || string(details["fields"]) != `["site_name"]` {
		t.Fatal("审计应仅记录新版本及变更的站名字段")
	}
	full["revision"] = json.RawMessage("7")
	legacy, err = json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	// 同一登录令牌在个人授权撤销后立即受到约束，旧页面不得回写已隐藏字段。
	if err := repos.RBAC.ReplaceUserPermissionOverrides(userIDs["owner"], []repository.PermissionOverrideInput{
		{
			PermissionCode: "notification:read",
			Effect:         "deny",
		},
		{
			PermissionCode: "integration:write",
			Effect:         "deny",
		},
	}); err != nil {
		t.Fatal(err)
	}
	readSite(owner, baseFields+" "+seoFields+" "+scriptFields+" canonical_base")
	// snapshot 覆盖三份配置和审计明细，拒绝请求不能留下任何写入。
	snapshot := func() string {
		t.Helper()
		var records []any
		for _, table := range []string{"home_configs", "site_settings", "ai_policy_settings", "operation_logs"} {
			var rows []map[string]any
			if err := tx.Table(table).Order("id").Find(&rows).Error; err != nil {
				t.Fatal(err)
			}
			records = append(records, rows)
		}
		b, err := json.Marshal(records)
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
	request(web, site, `{"revision":7}`, 400)
	request(web, site, `{"revision":7,"site_name":null}`, 400)
	request(web, site, `{"revision":7,"SITE_NAME":"bad"}`, 400)
	request(web, site, `{"revision":7,"site_name":"first","site_name":"other"}`, 400)
	request(web, site, `{"revision":7,"site_name":"first","updated_by":567}`, 400)
	request(notify, site, `{"revision":7,"notification_email":"invalid"}`, 400)
	request(integration, site, `{"revision":7,"ga_tracking_id":"https://example.com"}`, 400)
	request(integration, site, `{"revision":7,"baidu_tongji_id":"<script>"}`, 400)
	request(seo, site, `{"revision":7,"same_as":[null]}`, 400)
	request(seo, site, `{"revision":7,"seo_title":"draft","canonical_base":""}`, 403)
	request(seo, site, `{"revision":7,"seo_title":"draft","custom_head_code":"demo-head"}`, 403)
	request(seo, site, `{"revision":7,"seo_title":"draft","notification_email":""}`, 403)
	request(reader, site, `{"revision":7,"site_name":"draft"}`, 403)
	request(owner, site, string(legacy), 403)
	request(web, site, string(legacy), 403)
	request(web, site, `{"revision":7,"notification_email":"private@example.com"}`, 403)
	request(web, site, website, 409)
	request(seo, site, `{"revision":6,"seo_title":"旧标题"}`, 409)
	if got := snapshot(); got != before {
		t.Fatal("被拒绝的请求改变了配置或操作记录")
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
	homeReader := user("homereader", "homepage:read")
	request(homeReader, home, "", 200)
	if err := repos.HomeConfig.SaveHomeSections(map[string]json.RawMessage{
		"project_showcase": json.RawMessage(`{"featured_project_ids":[9999999]}`),
		"case_showcase":    json.RawMessage(`{"featured_case_ids":[9999999]}`),
	}); err != nil {
		t.Fatal(err)
	}
	failedTable := ""
	if err := db.Callback().Query().Before("gorm:query").Register("test:read_failure", func(q *gorm.DB) {
		if q.Statement.Table == failedTable {
			q.AddError(errors.New("injected storage error"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"home_configs", "projects", "cases"} {
		failedTable = table
		if body := request(homeReader, home, "", 500); strings.Contains(body, "injected") || strings.Contains(body, "advantage_section") {
			t.Fatal("读取失败时返回了内部错误或部分首页表单", body)
		}
		request("", "home-config", "", 500)
	}
	failedTable = "site_settings"
	request(reader, site, "", 500)
	request("", "site-config", "", 500)
	request(web, site, `{"revision":7,"site_name":"bad"}`, 500)
	request(editor, home, `{"project_showcase":{"featured_project_ids":[9999999]}}`, 400)
}
