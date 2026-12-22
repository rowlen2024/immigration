//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策草稿提取前后原文和账号授权的回归测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package extraction

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/internal/policytest"
)

// draftModel 按真实解析回调返回合成建议，并允许模拟请求期间账号停用。
type draftModel struct {
	// t 记录模型调用的输入错误。
	t *testing.T
	// calls 记录实际发起提取的次数。
	calls int
	// active 是采纳建议时的账号状态。
	active bool
}

// ExtractPolicy 验证只向模型提供范围和脱敏材料，且保留当前编辑身份。
func (m *draftModel) ExtractPolicy(_ context.Context, uid uint64, system, user string, parse func(string) (string, error)) (string, error) {
	m.t.Helper()
	m.calls++
	if uid != 7 || system != Instruction || !strings.Contains(user, proposalMaterial) || strings.Contains(user, "https://") {
		m.t.Fatalf("提取参数错误 %d %s", uid, user)
	}
	return parse(proposalReply)
}

// ActiveUser 回传模型完成后的账号状态。
func (m *draftModel) ActiveUser(_ context.Context, uid uint64) bool {
	return uid == 7 && m.active
}

// TestDraftSourceRecheck 确认读取原版本后再调用模型，采纳建议前重新核对来源、权限和账号。
func TestDraftSourceRecheck(t *testing.T) {
	for _, state := range []string{"正常", "首次读取版本冲突", "在途来源撤权", "在途编辑撤权", "在途账号停用"} {
		t.Run(state, func(t *testing.T) {
			rule := policytest.Example()
			row := model.PolicySource{
				ID:       13,
				Revision: 9,
				URL:      rule.Sources[0].URL + "guide.pdf",
				Material: "【第 1 页】\n目录\n【第 2 页】\n" + proposalMaterial,
			}
			m := &draftModel{
				t:      t,
				active: state != "在途账号停用",
			}
			reads := 0
			source := func(_ context.Context, id, revision uint64) (model.PolicySource, error) {
				reads++
				if id != row.ID || revision != row.Revision || reads != m.calls+1 {
					t.Fatalf("来源修订号或读取顺序错误 %d %d %d", id, revision, reads)
				}
				if state == "首次读取版本冲突" || state == "在途来源撤权" && reads == 2 {
					return model.PolicySource{}, ai.ErrConflict
				}
				return row, nil
			}
			allowed := func(uid uint64, permission string) (bool, error) {
				if uid != 7 || permission != "ai:policy" || reads != 2 || m.calls != 1 {
					t.Fatal("未在模型返回并重读原件后复验权限")
				}
				return state != "在途编辑撤权", nil
			}
			svc := New(m, allowed, source)
			out, err := svc.Extract(t.Context(), 7, dto.PolicyExtract{
				SourceID:       row.ID,
				SourceRevision: row.Revision,
				Scope:          rule.Scope,
				Budget:         1,
			})
			if state == "正常" {
				if err != nil || m.calls != 1 || reads != 2 || out.Draft.Sources[0].URL != row.URL+"#page=2" || out.Draft.Scope != rule.Scope {
					t.Fatal(out, err)
				}
				return
			}
			if !reflect.DeepEqual(out, dto.PolicyProposal{}) {
				t.Fatal("授权失效后仍返回了建议")
			}
			if state == "首次读取版本冲突" {
				if !errors.Is(err, ai.ErrConflict) || reads != 1 || m.calls != 0 {
					t.Fatal("过期版本进入模型", err)
				}
				return
			}
			if reads != 2 || m.calls != 1 {
				t.Fatal("未在模型完成后重读一次原件")
			}
			if state == "在途来源撤权" {
				if !errors.Is(err, ai.ErrConflict) {
					t.Fatal("未返回版本冲突", err)
				}
				return
			}
			var denied *ai.Error
			if !errors.As(err, &denied) || denied.Code != 403 {
				t.Fatal("账号权限变更后仍可提取", err)
			}
		})
	}
}
