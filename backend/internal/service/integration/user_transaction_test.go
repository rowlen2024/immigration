//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  用户和权限事务回归
//
//  Date: 2026-12-23
//  Author: mixlinker

package integration

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/servicetest"
)

func TestUserPermissionTransactionMySQL(t *testing.T) {
	db := servicetest.Open(t)
	repos := repository.New(db)
	defer repository.SetDefaultDB(nil)
	svc := service.New(repos, &config.Config{}).User
	name := fmt.Sprintf("user-tx-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		if err := db.Where("username = ?", name).Delete(&model.User{}).Error; err != nil {
			t.Error(err)
		}
	})

	// 先让用户写入成功，再模拟覆盖记录插入失败，检查外层事务是否回滚。
	forced := errors.New("模拟保存权限覆盖失败")
	reject := true
	if err := db.Callback().Create().Before("gorm:create").Register("test:reject_override", func(tx *gorm.DB) {
		if reject && tx.Statement.Table == "user_permission_overrides" {
			tx.AddError(forced)
		}
	}); err != nil {
		t.Fatal(err)
	}
	overrides := []dto.PermissionOverrideRequest{{
		PermissionCode: "projects:read",
		Effect:         "deny",
	}}
	if _, err := svc.Create(name, "test-only", "原名", "viewer", overrides); !errors.Is(err, forced) {
		t.Fatalf("预期创建用户时覆盖写入失败: %v", err)
	}
	if _, err := repos.User.FindByUsername(name); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("创建失败后仍存在用户: %v", err)
	}

	reject = false
	user, err := svc.Create(name, "test-only", "原名", "viewer", overrides)
	if err != nil {
		t.Fatal(err)
	}
	reject = true
	_, err = svc.Update(user.ID, dto.UpdateUserRequest{
		DisplayName: "新名",
		Role:        "editor",
		PermissionOverrides: []dto.PermissionOverrideRequest{{
			PermissionCode: "cases:read",
			Effect:         "allow",
		}},
	})
	if !errors.Is(err, forced) {
		t.Fatalf("预期更新用户时覆盖写入失败: %v", err)
	}
	stored, err := repos.User.FindByID(user.ID)
	if err != nil || stored.DisplayName != "原名" || stored.Role != "viewer" {
		t.Fatalf("更新失败后用户信息应保持不变: %v", err)
	}
	// 不传覆盖参数时只更新用户，显式传 [] 时才清空旧覆盖。
	if _, err := svc.Update(user.ID, dto.UpdateUserRequest{DisplayName: "已修改"}); err != nil {
		t.Fatal(err)
	}
	got, err := repos.RBAC.FindUserPermissionOverrides(user.ID)
	if err != nil || len(got) != 1 || got[0].Permission.Code != "projects:read" || got[0].Effect != "deny" {
		t.Fatalf("原权限覆盖丢失: %v, %v", got, err)
	}
	if _, err := svc.Update(user.ID, dto.UpdateUserRequest{PermissionOverrides: []dto.PermissionOverrideRequest{}}); err != nil {
		t.Fatal(err)
	}
	if got, err := repos.RBAC.FindUserPermissionOverrides(user.ID); err != nil || len(got) != 0 {
		t.Fatalf("显式清空权限覆盖失败: %v, %v", got, err)
	}
}
