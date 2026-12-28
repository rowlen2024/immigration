//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  官方政策自动维护和新公告入库依赖的授权、证据与评估契约
//
//  Date: 2026-12-22
//  Author: mixlinker

package maintenance

import (
	"context"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

// Material 保存单份官方原文，网址仅供本地核验。
type Material struct {
	// URL 绑定来源原件，不传给模型。
	URL string `json:"-"`
	// Title 是采集来源的标题。
	Title string `json:"title"`
	// Text 是仅供本轮核验的材料。
	Text string `json:"text"`
}

// Decision 保存两轮提取和核验后的决策及候选政策。
type Decision struct {
	// Action 表明创建、修订、保持原状或无关。
	Action string
	// Rule 仅在需要发布或核对时提供。
	Rule policy.Rule
}

// Authorization 仅包含本次自动维护依赖的开关、版本、额度和来源授权。
type Authorization struct {
	// Enabled 表示监测与自动维护已同时启用。
	Enabled bool
	// Revision 标识领取时的配置，关闭后再开启也会变化。
	Revision uint64
	// ModelDailyLimit 是本轮可使用的模型日限额。
	ModelDailyLimit int
	// TrustedURL 检查公告及其上级目录是否属于本轮授权。
	TrustedURL func(string) bool
	// discovery 只在独立入库的提取和逐项核对期间设置，不影响已有版本维护。
	discovery *discoveryWork
}

// Allows 在每次请求以及提交时核对开始时的授权，防止沿用已撤销的配置。
func (a Authorization) Allows(start Authorization) bool {
	return a.Enabled && a.Revision == start.Revision && a.ModelDailyLimit == start.ModelDailyLimit
}

// Settings 限定维护流程只读取自动维护授权，其他配置仅供知识库组装。
type Settings interface {
	// Automation 返回当前快照的自动维护权限。
	Automation() Authorization
}

// Assess 在事务外完成原文提取与独立核验。首次入库时原政策为空。
type Assess func(context.Context, Authorization, *policy.Rule, []Material, string) (Decision, error)

// Check 是一条政策版本对应的证据核验结果。
type Check struct {
	// Item 包含可复核标识、状态和原因。
	Item dto.PolicyKnowledgeItem
	// Fingerprint 仅绑定引用材料的内容。
	Fingerprint string
	// Material 是可用的引用原文，顺序与政策一致。
	Material []Material
	// Complete 表示已具备核验所需的材料与审核信息。
	Complete bool
	// NeedsAssessment 表示无法只靠已有证据续核。
	NeedsAssessment bool
	// Changed 表示原件相对已确认基线发生变化。
	Changed bool
	// MissingQuote 表示至少有一条短引不能定位。
	MissingQuote bool
	// Checked 是本轮依据中最早的成功检查时间。
	Checked time.Time
}

// Library 保留事务内锁定的引用来源和上级目录，供评估前后复核。
type Library struct {
	// ByURL 按原件地址查找引用，忽略页码。
	ByURL map[string]*model.PolicySource
	// ByID 包含上级目录，用于校验在途修订。
	ByID map[uint64]*model.PolicySource
	// Pending 是各目录仍在等待处理的公告数量。
	Pending map[uint64]int
	// Usable 按同一时刻的配置、采集时效与状态判定来源是否可用。
	Usable func(*model.PolicySource) bool
	// Check 按知识库统一规则生成核验状态和指纹。
	Check func(repository.KnowledgePolicy) Check
}

// Workflow 负责已有政策续核、新公告入库及审核后发布。
type Workflow[C Settings] struct {
	// Request 创建绑定本轮截止时间的政策仓储。
	Request func(context.Context) *repository.PolicyRepo
	// Settings 在入库事务内锁定并读取配置。
	Settings func(*repository.PolicyRepo) (C, error)
	// Library 锁定所引用的原件、目录和配置。
	Library func(*repository.PolicyRepo, time.Time, []string) (C, Library, error)
	// NewSource 为已锁定的单份新公告创建核验视图。
	NewSource func(C, *model.PolicySource, time.Time) Library
	// Index 将核准政策的展示字段同步到发布头。
	Index func(*model.Policy, *policy.Rule)
	// DatabaseError 将重复发布等已知库错误映射为业务错误。
	DatabaseError func(error) error
}
