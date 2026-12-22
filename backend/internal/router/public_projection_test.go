package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/handler"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// 直接走公开路由，避免处理器注册失误把后台设置返回给匿名请求。
func TestPublicSiteAndSitemap(t *testing.T) {
	db, err := gorm.Open(mysql.New(mysql.Config{
		DSN:                       "unused:unused@tcp(localhost:9910)/unused",
		SkipInitializeWithVersion: true,
	}), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.Callback().Query().After("gorm:query").Register("fixture:site", func(tx *gorm.DB) {
		if cfg, ok := tx.Statement.Dest.(*model.SiteSettings); ok {
			cfg.ConfigValue = json.RawMessage(`{"site_name":"Site","contact_email":"support@example.com","notification_email":"private@example.com","future_secret":"private"}`)
		}
	}); err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	registerPublicRoutes(r.Group("/api/v1"), handler.New(db, &config.Config{}))
	defer repository.SetDefaultDB(nil)
	get := func(path string) map[string]json.RawMessage {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/"+path, nil))
		var body struct {
			Data map[string]json.RawMessage `json:"data"`
		}
		if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" ||
			json.Unmarshal(w.Body.Bytes(), &body) != nil {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return body.Data
	}

	site := get("site-config")
	if string(site["contact_email"]) != `"support@example.com"` {
		t.Fatalf("missing support address: %s", site["contact_email"])
	}
	for _, key := range strings.Fields(`site_name site_logo site_favicon seo_title seo_description seo_keywords og_image
		canonical_base hero_title organization_name organization_description organization_logo organization_url same_as
		contact_phone contact_phone_2 contact_email contact_address contact_wechat contact_wechat_mp contact_wechat_video
		ga_tracking_id baidu_tongji_id custom_head_code custom_body_code copyright_text icp_number footer_tagline`) {
		if _, found := site[key]; !found {
			t.Errorf("missing public setting %q", key)
		}
		delete(site, key)
	}
	if len(site) != 0 {
		t.Fatalf("unexpected public settings: %v", site)
	}
	resources := get("sitemap-resources")
	for _, key := range []string{"projects", "pages", "cases"} {
		if string(resources[key]) != "[]" {
			t.Errorf("empty %s must be an array: %s", key, resources[key])
		}
	}
}
