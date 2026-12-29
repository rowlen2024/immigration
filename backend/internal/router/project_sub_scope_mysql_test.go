package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/servicetest"
)

// TestProjectSubScopeMySQL 经后台路由验证项目子项的归属、删除和旧表单重提。
func TestProjectSubScopeMySQL(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	tx := servicetest.Open(t).Session(&gorm.Session{
		// 固定更新时间，确保同值重提时 MySQL 不会仅因时间变化而报告已修改。
		NowFunc: func() time.Time { return now },
	}).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	user := model.User{
		Username: "project-sub-scope",
		Role:     "admin",
	}
	owner := model.Project{
		Slug: "sub-scope-owner",
		Name: "原项目",
	}
	other := model.Project{
		Slug: "sub-scope-other",
		Name: "其他项目",
	}
	for _, row := range []any{&user, &owner, &other} {
		if err := tx.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	cfg := &config.Config{
		JWTSecret: "project-sub-scope-test",
	}
	engine := Setup(tx, cfg)
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, model.JWTClaims{
		UserID:   user.ID,
		Username: user.Username,
		Role:     user.Role,
	}).SignedString([]byte(cfg.JWTSecret))
	if err != nil {
		t.Fatal(err)
	}

	// request 通过已授权的账号提交表单，以区分子项归属错误和账号权限错误。
	request := func(t *testing.T, method, path string, form map[string]any, want int) []byte {
		t.Helper()
		var body bytes.Buffer
		if form != nil {
			if err := json.NewEncoder(&body).Encode(form); err != nil {
				t.Fatal(err)
			}
		}
		req := httptest.NewRequest(method, "/api/v1/admin"+path, &body)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s 应返回 %d，实际 %d，响应 %s", method, path, want, w.Code, w.Body)
		}
		return w.Body.Bytes()
	}

	// checkResource 对六种子项使用同一组断言，表名和可编辑列名均取自下方固定样例。
	checkResource := func(resource, table, field string) {
		t.Run(resource, func(t *testing.T) {
			path := fmt.Sprintf("/projects/%d/%s", owner.ID, resource)
			// itemForm 模拟项目抽屉提交的展示字段，评价另需填写正文。
			itemForm := func(value string, order int) map[string]any {
				form := map[string]any{
					field:        value,
					"sort_order": order,
				}
				if resource == "testimonials" {
					form["content"] = "评价正文"
				}
				return form
			}
			// create 在原项目创建子项，初始排序值用于验证能否改回零值。
			create := func() uint64 {
				t.Helper()
				var res struct {
					// Data 是新增子项的持久化结果。
					Data struct {
						// ID 是数据库分配的子项编号。
						ID uint64 `json:"id"`
					} `json:"data"`
				}
				if err := json.Unmarshal(request(t, "POST", path, itemForm("原值", 7), 201), &res); err != nil {
					t.Fatal(err)
				}
				return res.Data.ID
			}
			// checkRow 直接核对归属、字段、原创建时间和软删除状态，避免默认过滤掩盖历史行被误删或恢复。
			checkRow := func(id, projectID uint64, value string, order int, deleted bool) {
				t.Helper()
				var count int64
				err := tx.Table(table).Where("id = ? AND project_id = ? AND "+field+" = ? AND sort_order = ?", id, projectID, value, order).
					Where("created_at = ? AND (deleted_at IS NOT NULL) = ?", now, deleted).Count(&count).Error
				if err != nil || count != 1 {
					t.Fatalf("子项 %d 预期归属项目 %d，值 %s，排序 %d，已软删 %t，错误 %v", id, projectID, value, order, deleted, err)
				}
			}
			id := create()
			ownPath := fmt.Sprintf("%s/%d", path, id)
			otherPath := fmt.Sprintf("/projects/%d/%s/%d", other.ID, resource, id)
			form := itemForm("新值", 0)
			request(t, "PUT", otherPath, form, 404)
			checkRow(id, owner.ID, "原值", 7, false)
			request(t, "DELETE", otherPath, nil, 404)
			checkRow(id, owner.ID, "原值", 7, false)

			// 项目抽屉省略项目编号。重复保存和表单携带其他项目编号均不能改变归属。
			request(t, "PUT", ownPath, form, 200)
			checkRow(id, owner.ID, "新值", 0, false)
			request(t, "PUT", ownPath, form, 200)
			form["project_id"] = other.ID
			request(t, "PUT", ownPath, form, 200)
			checkRow(id, owner.ID, "新值", 0, false)
			if resource == "cases" {
				// 独立案例管理允许改归属，旧项目下打开的表单随即失效。
				casePath := fmt.Sprintf("/cases/%d", id)
				var moved struct {
					// Data 是独立案例编辑成功后返回的记录。
					Data model.Case `json:"data"`
				}
				if err := json.Unmarshal(request(t, "PUT", casePath, form, 200), &moved); err != nil {
					t.Fatal(err)
				}
				if moved.Data.ProjectID == nil || *moved.Data.ProjectID != other.ID || (moved.Data.Project != nil && moved.Data.Project.ID != other.ID) {
					t.Fatal("案例转属后响应与新项目不一致")
				}
				checkRow(id, other.ID, "新值", 0, false)
				request(t, "PUT", ownPath, form, 404)
				request(t, "DELETE", ownPath, nil, 404)
				// 解除关联后原项目和新项目都无权从项目抽屉操作这条案例。
				request(t, "PUT", casePath, itemForm("独立案例", 0), 200)
				var detached model.Case
				if err := tx.First(&detached, id).Error; err != nil || detached.ProjectID != nil || detached.Name != "独立案例" {
					t.Fatal("案例未解除项目关联", detached.ProjectID, err)
				}
				request(t, "PUT", otherPath, form, 404)
				request(t, "DELETE", ownPath, nil, 404)
				request(t, "PUT", casePath, form, 200)
				ownPath = otherPath
			}
			delete(form, "project_id")
			request(t, "DELETE", ownPath, nil, 200)
			request(t, "PUT", ownPath, form, 404)
			request(t, "DELETE", ownPath, nil, 404)
			var count int64
			if err := tx.Table(table).Where("id = ?", id).Count(&count).Error; err != nil || count != 0 {
				t.Fatalf("硬删除后子项 %d 仍存在，错误 %v", id, err)
			}

			archived := create()
			if err := tx.Table(table).Where("id = ?", archived).Update("deleted_at", time.Now()).Error; err != nil {
				t.Fatal(err)
			}
			archivedPath := fmt.Sprintf("%s/%d", path, archived)
			request(t, "PUT", archivedPath, form, 404)
			request(t, "DELETE", archivedPath, nil, 404)
			checkRow(archived, owner.ID, "原值", 7, true)
		})
	}
	checkResource("requirements", "requirements", "label")
	checkResource("cost-items", "cost_items", "name")
	checkResource("timeline-phases", "timeline_phases", "title")
	checkResource("advantages", "project_advantages", "title")
	checkResource("cases", "cases", "name")
	checkResource("testimonials", "testimonials", "nickname")
}
