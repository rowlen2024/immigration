//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证长文分批失败后的定位、计量和续跑
//
//  Date: 2026-12-24
//  Author: mixlinker

package writing

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/skills"
)

// 本地替身只替换额度仓储和网关，经过正式执行器的错误转换。
type interruptedGateway struct {
	aigateway.Client
	calls int
}

func (g *interruptedGateway) Reserve(uint64, string, int) (bool, error) { return true, nil }

func (g *interruptedGateway) Complete(_ context.Context, req aigateway.Request) (aigateway.Response, error) {
	g.calls++
	switch g.calls {
	case 1:
		return aigateway.Response{}, aigateway.ErrTimeout
	case 2:
		return aigateway.Response{Content: `{"question":"如何整理","outline":["核对清单"],"references":[]}`}, nil
	case 5:
		return aigateway.Response{}, fmt.Errorf("private-proxy-detail: %w", aigateway.ErrTransport)
	case 6:
		return aigateway.Response{Content: "private-response"}, nil
	}
	var input struct{ Blocks []dto.WritingBlock }
	if err := json.Unmarshal([]byte(req.User), &input); err != nil {
		return aigateway.Response{}, err
	}
	draft := writingDraft{ArticleTitle: "整理清单", Blocks: input.Blocks}
	if g.calls == 3 {
		draft.Issues = []string{"前序待核内容"}
	}
	raw, err := json.Marshal(draft)
	return aigateway.Response{Content: string(raw)}, err
}

func TestWritingRetryKeepsPartialDraft(t *testing.T) {
	ctx := t.Context()
	g := &interruptedGateway{}
	exec := ai.Executor{Gateway: g, Vault: aigateway.Vault{Directory: t.TempDir()}, Limits: &ai.Limits{}, Quota: g}
	cfg := model.AISettings{
		Enabled: true, Provider: "openai", Protocol: "chat_completions", BaseURL: aigateway.OpenAIBase,
		Model: "fixture", TimeoutSeconds: 120, MaxConcurrent: 1, PerMinute: 20, PerDay: 100,
	}
	var err error
	cfg.TokenCipher, err = exec.Vault.Seal("fixture-secret", ai.Target(cfg), true)
	if err != nil {
		t.Fatal(err)
	}
	skill := model.AISkillVersion{Rules: seo.Rules{Steps: "检查", Requirements: "按原文核对"}}
	svc := New(Dependencies{
		ActiveUser:  func(context.Context, uint64) bool { return true },
		Permissions: func(uint64) ([]string, error) { return []string{"ai:seo", "ai:body", "pages:write"}, nil },
		Policies:    func(context.Context) Policies { return &adoptionStore{} },
		Models: Models{
			Settings: func(context.Context) (model.AISettings, error) { return cfg, nil },
			Skills: func(context.Context, []string) (map[string]model.AISkillVersion, error) {
				return map[string]model.AISkillVersion{skills.Common: skill, "writing-optimize": skill}, nil
			},
			Complete: exec.Complete,
		},
	})
	blocks := func(n int) []dto.WritingBlock {
		return []dto.WritingBlock{{ID: fmt.Sprintf("B%d", n), Kind: "paragraph", Text: "先整理手头的文件。"}}
	}
	task, err := svc.StartWriting(ctx, 3, dto.WritingInput{
		ClientRequestID: uuid.NewString(), Mode: "optimize", Scene: "seo-news", Subject: "整理清单",
		PartCount: 4, Budget: 18, Blocks: blocks(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	rev := func() uint64 {
		n, err := strconv.ParseUint(task.Revision, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for part := 2; part <= 4; part++ {
		task, err = svc.AddWritingPart(ctx, 3, task.TaskID, rev(), part, blocks(part))
		if err != nil {
			t.Fatal(err)
		}
	}
	for i, step := range []struct {
		action, stage string
		part, kept    int
		reason        string
	}{
		{"continue", "plan", 1, 0, "超时"},
		{"retry", "optimize", 1, 0, ""},
		{"continue", "optimize", 2, 1, ""},
		{"continue", "optimize", 3, 2, ""},
		{"continue", "optimize", 3, 2, "连接或读取失败"},
		{"retry", "optimize", 3, 2, "格式或结构"},
		{"retry", "optimize", 4, 3, ""},
		{"continue", "review", 1, 4, ""},
	} {
		task, err = svc.StepWriting(ctx, 3, task.TaskID, rev(), step.action, 0)
		if err != nil || task.Stage != step.stage || task.Part != step.part || task.Calls != i+1 || g.calls != task.Calls ||
			task.Budget != 18 || task.BodyApproved || len(task.Blocks) != step.kept {
			t.Fatalf("第 %d 步进度或预算不符：%+v %v", i+1, task, err)
		}
		if step.reason == "" {
			if task.State != "ready" || task.Reason != "" {
				t.Fatalf("成功后仍保留失败提示：%+v", task)
			}
		} else if task.State != "failed" || !strings.Contains(task.Reason, step.reason) || strings.Contains(task.Reason, "private") {
			t.Fatalf("第 %d 步失败分类不符：%s", i+1, task.Reason)
		}
		if step.kept > 0 && (len(task.Issues) != 1 || task.Issues[0] != "前序待核内容") {
			t.Fatal("前序待核内容未独立保留", task.Issues)
		}
	}
}
