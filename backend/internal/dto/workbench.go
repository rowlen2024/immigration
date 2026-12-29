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

// WorkbenchSummary 始终统计当前权限范围内筛选前的结果。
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

// WorkbenchCheckFilter 约束全站检查入口，筛选条件不改变查重范围。
type WorkbenchCheckFilter struct {
	// Page 为请求页码，从 1 开始。
	Page int `form:"page,default=1" binding:"min=1,max=10000000"`
	// PerPage 是每页条数。
	PerPage int `form:"per_page,default=20" binding:"min=1,max=20"`
	// Query 匹配编号、标题、名称或路径。
	Query string `form:"q" binding:"max=256"`
	// Kinds 允许把普通页面和新闻合并筛选。
	Kinds []string `form:"kind" collection_format:"csv" binding:"omitempty,max=5,dive,oneof=home page news category project"`
	// Issues 匹配任一选中问题。
	Issues []string `form:"issues" collection_format:"csv" binding:"omitempty,max=10,dive,oneof=标题缺失 描述缺失 标题重复 标题相似 描述重复 内容回退 全站回退 不收录 待核实 无异常"`
	// Indexable 沿用工作台收录筛选值。
	Indexable string `form:"indexable" binding:"omitempty,oneof=true false unknown"`
	// FocusID 仅用于从政策影响清单定位文章。
	FocusID uint64 `form:"focus_id" binding:"omitempty,gt=0"`
	// Refresh 要求跳过检查缓存并重新计算。
	Refresh bool `form:"refresh"`
}

// WorkbenchKey 用类型和编号共同定位一条记录。
type WorkbenchKey struct {
	// Kind 区分首页、普通页面、新闻、类目和项目。
	Kind string `json:"kind"`
	// ID 是来源主键，首页固定为 0。
	ID uint64 `json:"id"`
}

// WorkbenchPeer 为跨来源、跨页对照提供最少的定位和展示字段。
type WorkbenchPeer struct {
	// WorkbenchKey 标识被对照的记录。
	WorkbenchKey
	// Path 是官网相对路径。
	Path string `json:"path"`
	// Title 是最终展示标题。
	Title string `json:"title"`
	// Description 是最终展示描述。
	Description string `json:"description"`
}

// WorkbenchItem 仅供列表展示和后续按版本定位，不包含原稿。
type WorkbenchItem struct {
	// WorkbenchPeer 记录当前条目的定位和展示字段。
	WorkbenchPeer
	// Subject 是原文标题、名称或站点名。
	Subject string `json:"subject"`
	// TitleSource 说明展示标题取自哪个字段。
	TitleSource string `json:"title_source"`
	// DescriptionSource 说明展示描述取自哪个字段。
	DescriptionSource string `json:"description_source"`
	// Indexable 对应官网是否允许收录。
	Indexable bool `json:"indexable"`
	// Revision 标识本次检查的来源版本，与保存时的完整底稿版本分开。
	Revision string `json:"revision"`
	// Issues 列出检查发现的问题，无异常时返回空数组。
	Issues []string `json:"issues"`
	// Related 最多包含二十个有权查看的对照。
	Related []WorkbenchPeer `json:"related"`
}

// WorkbenchCheckResult 将授权范围内的统计和筛选后的当前页分开。
type WorkbenchCheckResult struct {
	// Summary 在筛选前按记录统计。
	Summary WorkbenchSummary `json:"summary"`
	// Page 为匹配范围内的实际页码。
	Page int `json:"page"`
	// Total 是筛选后的匹配总数。
	Total int `json:"total"`
	// Items 仅包含当前页的结果。
	Items []WorkbenchItem `json:"items"`
}
