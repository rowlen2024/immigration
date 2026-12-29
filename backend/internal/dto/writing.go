package dto

import (
	"time"

	"mygo-immigration/backend/internal/seo"
)

// WritingSEO 描述当前搜索文案及按文序提供的完整脱敏正文。
type WritingSEO struct {
	// Title 是当前搜索标题。
	Title string `json:"title"`
	// Description 是当前搜索描述。
	Description string `json:"description"`
	// Body 是可见正文或类目简介。
	Body string `json:"body,omitempty"`
}

// WritingInput 是页面编辑器、类目编辑器与工作台创建 SEO 任务的材料。
type WritingInput struct {
	// ClientRequestID 在同一账号内标识一次提交。
	ClientRequestID string `json:"client_request_id"`
	// Mode 仅接受 seo。
	Mode string `json:"mode"`
	// Scene 区分普通页面、新闻和类目。
	Scene string `json:"scene"`
	// Subject 是文章标题或类目名称。
	Subject string `json:"subject"`
	// Budget 为首次授权的模型调用次数。
	Budget int `json:"budget"`
	// PageID 标识已保存的底稿。
	PageID uint64 `json:"page_id"`
	// BaseRevision 与 PageID 一起绑定打开时的版本。
	BaseRevision string `json:"base_revision"`
	// SEO 包含待优化字段和正文。
	SEO WritingSEO `json:"seo"`
	// CategoryID 指定需要附带项目材料的类目。
	CategoryID uint64 `json:"category_id"`
	// ContextRevision 绑定类目项目预览版本。
	ContextRevision string `json:"context_revision"`
}

// WritingTask 返回单次 SEO 任务的进度和建议。
type WritingTask struct {
	// TaskID 由服务端分配。
	TaskID string `json:"task_id"`
	// Revision 是后续操作需要回传的版本。
	Revision string `json:"revision"`
	// State 表示执行状态。
	State string `json:"state"`
	// Stage 为编辑器与工作台使用的 seo 阶段标识。
	Stage string `json:"stage"`
	// Calls 是已经占用额度的调用次数。
	Calls int `json:"calls"`
	// Budget 是含重试授权在内的调用上限。
	Budget int `json:"budget"`
	// ExpiresAt 是当前任务的失效时间。
	ExpiresAt time.Time `json:"expires_at"`
	// ResumeAt 指示限频后的最早继续时间。
	ResumeAt *time.Time `json:"resume_at,omitempty"`
	// Reason 提供任务暂停、取消或失败的说明。
	Reason string `json:"reason,omitempty"`
	// SEO 是完成后返回的搜索优化结果。
	SEO *seo.Result `json:"seo,omitempty"`
}

// WritingAdoption 是编辑器复验后取得的一次性 SEO 采用凭证。
type WritingAdoption struct {
	// TaskID 标识提供建议的任务。
	TaskID string `json:"task_id"`
	// AdoptionRevision 区分同一任务先后签发的凭证。
	AdoptionRevision string `json:"adoption_revision"`
	// BaseRevision 为已有页面的版本，新建时为空。
	BaseRevision string `json:"base_revision"`
	// Fields 指定采用的搜索标题、描述或两项组合。
	Fields []string `json:"fields"`
}
