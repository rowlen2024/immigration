package dto

import (
	"time"

	"mygo-immigration/backend/internal/policy"
)

// WorkbenchFilter 仅供工作台使用，不改变原待办和单政策清单语义。
type WorkbenchFilter struct {
	Page      int      `form:"page,default=1" binding:"min=1,max=10000000"`
	PerPage   int      `form:"per_page,default=20" binding:"min=1,max=20"`
	Query     string   `form:"q" binding:"max=256"`
	Kind      string   `form:"kind" binding:"omitempty,oneof=page news"`
	State     string   `form:"state" binding:"omitempty,oneof=approved pending"`
	Reasons   []string `form:"reasons" collection_format:"csv" binding:"omitempty,max=5,dive,oneof=untracked review revise seo evidence"`
	Issues    []string `form:"issues" collection_format:"csv" binding:"omitempty,max=10,dive,oneof=标题缺失 描述缺失 标题重复 标题相似 描述重复 内容回退 全站回退 不收录 待核实 无异常"`
	Indexable *bool    `form:"indexable"`
	FocusID   uint64   `form:"focus_id" binding:"omitempty,gt=0"`
	Refresh   bool     `form:"refresh"`
}

// WorkbenchSummary 始终统计本来源全部文章。缺少审核权限时省略审查维度。
type WorkbenchSummary struct {
	All      int            `json:"all"`
	Pending  *int           `json:"pending,omitempty"`
	Approved *int           `json:"approved,omitempty"`
	Issues   map[string]int `json:"issues"`
	Reasons  map[string]int `json:"reasons,omitempty"`
}

type WorkbenchReview struct {
	PolicyPageReview
	ApprovedAt *time.Time       `json:"approved_at,omitempty"`
	Progress   []ReviewProgress `json:"progress,omitempty"`
}

// WorkbenchRelated 仅提供跨页对照用的公开文案。
type WorkbenchRelated struct {
	Path        string `json:"path"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type WorkbenchArticle struct {
	Source  PageAuditSource    `json:"source"`
	Review  *WorkbenchReview   `json:"review,omitempty"`
	Issues  []string           `json:"issues"`
	Related []WorkbenchRelated `json:"related"`
}

type WorkbenchResult struct {
	Summary WorkbenchSummary   `json:"summary"`
	Items   []WorkbenchArticle `json:"items"`
	Total   int                `json:"total"`
	Page    int                `json:"page"`
}

// ReviewHistoryItem 不返回审核凭据、用户材料或任务编号。
type ReviewHistoryItem struct {
	ID        uint64    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Action    string    `json:"action"`
	Result    string    `json:"result"`
	Total     int       `json:"total"`
	Assessed  int       `json:"assessed"`
	Missing   int       `json:"missing"`
	Current   bool      `json:"current"`
	HasDetail bool      `json:"has_detail"`
}

// ReviewHistoryDetail 仅记录当次政策核对结果，不保留全文、任务编号或写作材料。
type ReviewHistoryDetail struct {
	RequiresProjects bool           `json:"requires_projects,omitempty"`
	Checks           []WritingCheck `json:"checks"`
	Issues           []string       `json:"issues,omitempty"`
	Evidence         []policy.Check `json:"evidence,omitempty"`
}
