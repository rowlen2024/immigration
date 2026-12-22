//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策待核草稿的输入校验、授权原文读取、模型调用与响应前重验
//
//  Date: 2026-12-22
//  Author: mixlinker

package extraction

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

// Model 仅暴露政策提取使用的计量调用和账号状态检查。
type Model interface {
	// ExtractPolicy 执行一次模型调用并在计量期间完成输出解析。
	ExtractPolicy(context.Context, uint64, string, string, func(string) (string, error)) (string, error)
	// ActiveUser 复查当前账号能否继续使用模型结果。
	ActiveUser(context.Context, uint64) bool
}

// Service 处理待核草稿，不持有政策发布和写作的服务。
type Service struct {
	// model 按当前编辑的权限与模型额度生成建议。
	model Model
	// permission 在模型返回后复查当前权限。
	permission func(uint64, string) (bool, error)
	// source 按来源编号和修订号重读实时授权的材料。
	source func(context.Context, uint64, uint64) (model.PolicySource, error)
}

// New 绑定当前应用的模型、权限查询和原件读取能力。
func New(m Model, permission func(uint64, string) (bool, error), source func(context.Context, uint64, uint64) (model.PolicySource, error)) *Service {
	return &Service{
		model:      m,
		permission: permission,
		source:     source,
	}
}

// Extract 根据粘贴的材料或明确指定的来源版本生成待人工核对的政策草稿。
func (s *Service) Extract(ctx context.Context, uid uint64, in dto.PolicyExtract) (dto.PolicyProposal, error) {
	var empty, out dto.PolicyProposal
	if uid == 0 || in.Budget != 1 || !evidence.ScopeOK(in.Scope, true) || (in.SourceID == 0) != (in.SourceRevision == 0) || (in.SourceID == 0) == (in.Material == "") || !evidence.Text(in.Anchor, 280) || in.SourceID == 0 && in.Anchor != "" {
		return empty, ai.ErrBadRequest
	}
	var sourceURL string
	if in.SourceID != 0 {
		row, err := s.source(ctx, in.SourceID, in.SourceRevision)
		if err != nil {
			return empty, err
		}
		in.Material, sourceURL = evidence.ModelExcerpt(row.Material, in.Anchor, in.Scope), row.URL
		if in.Material == "" {
			return empty, evidence.Invalid("未定位到可安全提取的完整段落，请核对原文定位词或粘贴脱敏材料。")
		}
	}
	if strings.TrimSpace(in.Material) == "" || in.SourceID == 0 && !evidence.Text(in.Material, evidence.ModelCharacters) {
		return empty, ai.ErrBlocked
	}
	user, err := json.Marshal(struct {
		// Scope 是由编辑指定且禁止模型替换的适用范围。
		Scope policy.Scope `json:"scope"`
		// Material 是白名单校验通过的原文段落。
		Material string `json:"material"`
	}{
		Scope:    in.Scope,
		Material: in.Material,
	})
	if err != nil {
		return empty, err
	}
	_, err = s.model.ExtractPolicy(ctx, uid, Instruction, string(user), func(raw string) (string, error) {
		var parseErr error
		out, parseErr = parseProposal(raw, in.Material, sourceURL, in.Scope, evidence.Day(time.Now()))
		return "proposal", parseErr
	})
	if err != nil {
		return empty, err
	}
	if in.SourceID != 0 {
		// 模型调用可能跨过来源修订、撤权或采集失效。按原修订号重新读取后再定位页码。
		row, err := s.source(ctx, in.SourceID, in.SourceRevision)
		if err != nil {
			return empty, err
		}
		if !evidence.LocateQuote(row.Material, &out.Draft.Sources[0]) {
			return empty, evidence.Invalid("建议引文无法唯一定位到 PDF 原页，请核对章节及页码。")
		}
	}
	if ok, err := s.permission(uid, "ai:policy"); err != nil || !ok || !s.model.ActiveUser(ctx, uid) {
		return empty, &ai.Error{
			Code:    403,
			Message: "当前账号无权维护政策",
		}
	}
	return out, nil
}
