//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  来源授权清单和监测运行配置
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/writing/retrieval"
)

// 每次请求或任务使用自己的配置快照，处理整批来源时不逐条查询数据库。
type policySettings struct {
	dto.PolicySettings
	resources map[string]bool
}

func (cfg policySettings) autoEnabled() bool { return cfg.MonitorEnabled && cfg.AutoReview }

func (cfg policySettings) approvedDirectory(raw string) bool {
	for _, root := range cfg.SourcePrefixes {
		if strings.HasPrefix(raw, root) {
			return true
		}
	}
	return false
}

func (cfg policySettings) trustedURL(raw string) bool {
	target := policyfetch.ResourceURL(raw)
	return target != "" && evidence.OfficialSource(raw) && (cfg.resources[target] || cfg.approvedDirectory(target))
}

func policyDirectory(raw string) bool {
	if !strings.HasSuffix(raw, "/") || strings.ContainsAny(raw, "%?#") || policyfetch.ResourceURL(raw) == "" || !evidence.OfficialSource(raw) {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.Path != "/"
}

// 旧环境里无效的地址从未获得授权。只回显可用地址，保存时则逐项提示错误。
func parsePolicySettings(in dto.PolicySettings, strict bool) (policySettings, error) {
	cfg := policySettings{
		PolicySettings: in,
		resources:      make(map[string]bool),
	}
	cfg.SourceURLs = make([]string, 0, len(in.SourceURLs))
	cfg.SourcePrefixes = make([]string, 0, len(in.SourcePrefixes))
	for i, raw := range in.SourceURLs {
		raw = strings.TrimSpace(raw)
		resource := policyfetch.ResourceURL(raw)
		if resource == "" || !evidence.OfficialSource(raw) {
			if strict {
				return policySettings{}, evidence.Invalid(fmt.Sprintf("第 %d 个完整网址无效，请使用认可的官方 HTTPS 地址，不含查询参数", i+1))
			}
			continue
		}
		if !cfg.resources[resource] {
			cfg.SourceURLs = append(cfg.SourceURLs, resource)
			cfg.resources[resource] = true
		}
	}
	seen := make(map[string]bool)
	for i, raw := range in.SourcePrefixes {
		raw = strings.TrimSpace(raw)
		if !policyDirectory(raw) {
			if strict {
				return policySettings{}, evidence.Invalid(fmt.Sprintf("第 %d 个栏目目录无效，请使用以 / 结尾的官方 HTTPS 子目录，不能填写站点根目录", i+1))
			}
			continue
		}
		if !seen[raw] {
			cfg.SourcePrefixes = append(cfg.SourcePrefixes, raw)
			seen[raw] = true
		}
	}
	if cfg.ModelDailyLimit < 0 {
		return policySettings{}, evidence.Invalid("每日模型请求上限必须是非负整数")
	}
	if cfg.EmbedModel != "" && !retrieval.ValidEmbeddingModel(cfg.EmbedModel) {
		if strict {
			return policySettings{}, evidence.Invalid("请填写本地嵌入模型名称，不支持网址或云端模型")
		}
		cfg.EmbedModel = ""
	}
	return cfg, nil
}

func envPolicySettings() policySettings {
	limit := 10
	if raw := os.Getenv("AI_POLICY_MODEL_DAILY_LIMIT"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			n = 0
		}
		limit = n
	}
	auto := os.Getenv("AI_POLICY_AUTO_REVIEW")
	cfg, _ := parsePolicySettings(dto.PolicySettings{
		SourceURLs:      strings.Fields(os.Getenv("AI_POLICY_SOURCE_URLS")),
		SourcePrefixes:  strings.Fields(os.Getenv("AI_POLICY_SOURCE_PREFIXES")),
		MonitorEnabled:  os.Getenv("AI_POLICY_MONITOR_ENABLED") == "true",
		AutoReview:      auto == "" || auto == "true",
		ModelDailyLimit: limit,
		EmbedModel:      os.Getenv("AI_POLICY_EMBED_MODEL"),
	}, false)
	return cfg
}

func loadPolicySettings(r *repository.PolicyRepo, lock bool) (policySettings, error) {
	row, err := r.PolicySettings(lock)
	if err != nil {
		return policySettings{}, err
	}
	// 仅当单例仍处于未保存状态时沿用环境值。空清单、false、0 都是有效的显式配置。
	if row.Revision == 0 {
		return envPolicySettings(), nil
	}
	return parsePolicySettings(row.PolicySettings, true)
}

func (s *Service) Settings(ctx context.Context) (dto.PolicySettings, error) {
	cfg, err := loadPolicySettings(s.repo.ForRequest(ctx), false)
	return cfg.PolicySettings, err
}

func (s *Service) SaveSettings(ctx context.Context, uid uint64, in dto.PolicySettings) (dto.PolicySettings, error) {
	var empty dto.PolicySettings
	if uid == 0 || in.Revision == ^uint64(0) || in.SourceURLs == nil || in.SourcePrefixes == nil {
		return empty, ai.ErrBadRequest
	}
	in.EmbedModel = strings.TrimSpace(in.EmbedModel)
	cfg, err := parsePolicySettings(in, true)
	if err != nil {
		return empty, err
	}
	// 保存可以直接由旧表单发起，先检查持久化快照是否丢失或损坏，再由数据库比较版本。
	r := s.repo.ForRequest(ctx)
	if _, err := loadPolicySettings(r, false); err != nil {
		return empty, err
	}
	cfg.Revision++
	ok, err := r.SavePolicySettings(&repository.PolicySettings{
		PolicySettings: cfg.PolicySettings,
		UpdatedBy:      uid,
	})
	if err != nil {
		return empty, err
	}
	if !ok {
		return empty, &ai.Error{
			Code:    409,
			Message: "监测配置已被其他人修改，请重新加载后再保存",
		}
	}
	return cfg.PolicySettings, nil
}

// CheckSettings 沿用运行时的授权读取规则检查持久化配置，不发起采集和模型调用。
func CheckSettings(ctx context.Context, r *repository.PolicyRepo) error {
	_, err := loadPolicySettings(r.ForRequest(ctx), false)
	return err
}

// EmbeddingModel 读取当前请求的写作辅助检索模型配置。
func EmbeddingModel(r *repository.PolicyRepo) (string, error) {
	cfg, err := loadPolicySettings(r, false)
	return cfg.EmbedModel, err
}
