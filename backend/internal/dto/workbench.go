package dto

// WorkbenchFilter 仅供工作台使用，按已发布文章筛选 SEO 检查结果。
type WorkbenchFilter struct {
	Page      int      `form:"page,default=1" binding:"min=1,max=10000000"`
	PerPage   int      `form:"per_page,default=20" binding:"min=1,max=20"`
	Query     string   `form:"q" binding:"max=256"`
	Kind      string   `form:"kind" binding:"omitempty,oneof=page news"`
	Issues    []string `form:"issues" collection_format:"csv" binding:"omitempty,max=10,dive,oneof=标题缺失 描述缺失 标题重复 标题相似 描述重复 内容回退 全站回退 不收录 待核实 无异常"`
	Indexable *bool    `form:"indexable"`
	FocusID   uint64   `form:"focus_id" binding:"omitempty,gt=0"`
	Refresh   bool     `form:"refresh"`
}

// WorkbenchSummary 始终统计本来源全部文章。
type WorkbenchSummary struct {
	All    int            `json:"all"`
	Issues map[string]int `json:"issues"`
}

// WorkbenchRelated 仅提供跨页对照用的公开文案。
type WorkbenchRelated struct {
	Path        string `json:"path"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type WorkbenchArticle struct {
	Source  PageAuditSource    `json:"source"`
	Issues  []string           `json:"issues"`
	Related []WorkbenchRelated `json:"related"`
}

type WorkbenchResult struct {
	Summary WorkbenchSummary   `json:"summary"`
	Items   []WorkbenchArticle `json:"items"`
	Total   int                `json:"total"`
	Page    int                `json:"page"`
}
