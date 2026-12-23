//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证写作任务在追加预算后的在途取消和调用计量
//
//  Date: 2026-12-22
//  Author: mixlinker

package assistant

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/identity"
	"mygo-immigration/backend/internal/service/writing"
	"mygo-immigration/backend/internal/servicetest"
)

// retryGateway 在第二次模型请求已发出、应答尚未返回时模拟编辑取消。
type retryGateway struct {
	// fakeAI 首次返回无效内容，重试时仍返回迟到的成功结果。
	fakeAI
	// cancelRetry 用请求的上下文验证取消已传递给网关。
	cancelRetry func(context.Context)
}

// Complete 让测试在真实服务释放任务锁之后执行取消请求。
func (g *retryGateway) Complete(ctx context.Context, req aigateway.Request) (aigateway.Response, error) {
	if len(g.calls) == 1 {
		g.cancelRetry(ctx)
	}
	return g.fakeAI.Complete(ctx, req)
}

// TestWritingCancelExtendedRetryMySQL 验证真实服务凭重试前版本取消，拒绝旧版本且不退还已发出的调用。
func TestWritingCancelExtendedRetryMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repos := repository.New(tx)
	models := New(repos.AI, &config.Config{})
	rbac := identity.NewRBACService(repos.RBAC, repos.User)
	writer := writing.New(WritingDependencies(repos, models, rbac.EffectivePermissions, time.Now))
	client, _ := officialTestGateway(t, repos.Policies)
	models.vault = client.vault
	// uid 为事务内的独立写作账号。
	const uid = 71945
	if err := tx.Create(&model.User{
		ID:       uid,
		Username: "cancel-retry-editor",
		Role:     "admin",
		Status:   1,
	}).Error; err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	gateway := &retryGateway{
		fakeAI: fakeAI{
			trialReply: "无效响应",
		},
	}
	models.gateway = gateway
	start, err := writer.StartWriting(ctx, uid, dto.WritingInput{
		ClientRequestID: uuid.NewString(),
		Mode:            "seo",
		Scene:           "seo-page",
		Budget:          1,
		Subject:         "文件归档准备",
	})
	if err != nil || start.Revision != "1" {
		t.Fatal(start, err)
	}
	failed, err := writer.StepWriting(ctx, uid, start.TaskID, 1, "continue", 0)
	if err != nil || failed.Revision != "3" || failed.State != "failed" || failed.Calls != 1 {
		t.Fatal(failed, err)
	}
	gateway.cancelRetry = func(req context.Context) {
		if _, err := writer.CancelWriting(ctx, uid, start.TaskID, 2); err != ai.ErrConflict || req.Err() != nil {
			t.Fatal("上一阶段的取消干扰了当前请求", err, req.Err())
		}
		cancelled, err := writer.CancelWriting(ctx, uid, start.TaskID, 3)
		if err != nil || cancelled.State != "cancelled" || req.Err() != context.Canceled {
			t.Fatal("重试未取消", cancelled, err, req.Err())
		}
	}
	if _, err := writer.StepWriting(ctx, uid, start.TaskID, 3, "retry", 1); err != ai.ErrConflict {
		t.Fatal("取消后仍接收模型响应", err)
	}
	final, err := writer.GetWriting(ctx, uid, start.TaskID)
	if err != nil || final.State != "cancelled" || final.SEO != nil || final.Calls != 2 || final.Budget != 2 || len(gateway.calls) != 2 {
		t.Fatal(final, err)
	}
	var calls int
	if err := tx.Raw("SELECT SUM(calls) FROM ai_daily_usage WHERE user_id=?", uid).Scan(&calls).Error; err != nil || calls != 2 {
		t.Fatal("取消影响了已经发出的调用计量", calls, err)
	}
}
