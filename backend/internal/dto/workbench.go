package dto

// WorkbenchSummary 始终统计当前权限范围内筛选前的结果。
type WorkbenchSummary struct {
	All    int            `json:"all"`
	Issues map[string]int `json:"issues"`
}

// WorkbenchCheckFilter 约束全站检查入口，筛选条件不改变查重范围。
type WorkbenchCheckFilter struct {
	// Correction 为空时沿用纯 SEO 查询。
	Correction string `form:"correction" binding:"omitempty,oneof=all unchecked active recheck partial completed"`
	// Handling 可与核查结果组合筛选，使用相同的可见任务范围。
	Handling string `form:"handling" binding:"omitempty,oneof=pending handled unchanged unavailable unknown"`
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

// CorrectionDecisions 只统计实际操作。旧 accepted 同时用于预选与保存，无从确认是否写回。
type CorrectionDecisions struct {
	SavedCount   int `json:"saved_count"`
	IgnoredCount int `json:"ignored_count"`
	LegacyCount  int `json:"legacy_count"`
}

func (d CorrectionDecisions) Handling(status string, count int) string {
	switch {
	case status != "completed" && status != "partial":
		return ""
	case count == 0 && status == "completed":
		return "unchanged"
	case count == 0:
		return "unavailable"
	case d.LegacyCount > 0:
		return "unknown"
	case d.SavedCount+d.IgnoredCount == count:
		return "handled"
	default:
		return "pending"
	}
}

// WorkbenchCorrection 只表示本人在该文章上最新可见的一次检查，零编号表示尚未检查。
type WorkbenchCorrection struct {
	CorrectionDecisions
	HandlingState string `json:"handling"`
	Stage         string `json:"stage,omitempty"`
	ID            uint64 `json:"id"`
	Status        string `json:"status"`
	Count         int    `json:"count"`
	Stale         bool   `json:"stale"`
	State         string `json:"state"`
}

// ActiveCorrection 供工作台跨页跟踪任务，不返回原稿、建议或运行断点。
type ActiveCorrection struct {
	ID     uint64 `json:"id"`
	PageID uint64 `json:"page_id"`
	Status string `json:"status"`
}

type WorkbenchProgress struct {
	Handling    map[string]int     `json:"handling"`
	Partial     int                `json:"partial"`
	Completed   int                `json:"completed"`
	Today       int64              `json:"today"`
	Active      int                `json:"active"`
	Recheck     int                `json:"recheck"`
	ActiveTasks []ActiveCorrection `json:"active_tasks"`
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
	Correction *WorkbenchCorrection `json:"correction,omitempty"`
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
	Progress *WorkbenchProgress `json:"correction_progress,omitempty"`
	// Summary 在筛选前按记录统计。
	Summary WorkbenchSummary `json:"summary"`
	// Page 为匹配范围内的实际页码。
	Page int `json:"page"`
	// Total 是筛选后的匹配总数。
	Total int `json:"total"`
	// Items 仅包含当前页的结果。
	Items []WorkbenchItem `json:"items"`
}

// WorkbenchSelection 只接收浏览器匹配出的站内标识，不携带搜索表现数据。
type WorkbenchSelection struct {
	// Keys 是允许跳转到工作台的文章及类目标识。
	Keys []WorkbenchKey `json:"keys" binding:"required,min=1"`
}

// WorkbenchPath 用于浏览器内的搜索表现匹配。
type WorkbenchPath struct {
	// WorkbenchKey 标识站内记录。
	WorkbenchKey
	// Path 为官网相对路径。
	Path string `json:"path"`
	// Subject 是原始标题或名称。
	Subject string `json:"subject"`
	// Indexable 说明官网是否允许收录。
	Indexable bool `json:"indexable"`
}

// WorkbenchPaths 按本次读取权限返回路径目录。
type WorkbenchPaths struct {
	// CanonicalBase 用于区分本站与外站链接。
	CanonicalBase string `json:"canonical_base"`
	// Items 包含各页的路径，不包含正文或检查结果。
	Items []WorkbenchPath `json:"items"`
}

// WorkbenchRef 定位检查时的版本，后续复验同时携带完整底稿版本。
type WorkbenchRef struct {
	// Kind 区分可编辑的四种来源。
	Kind string `json:"kind" binding:"required,oneof=page news category project"`
	// ID 是来源主键。
	ID uint64 `json:"id" binding:"required"`
	// Revision 来自全站检查。
	Revision string `json:"revision" binding:"required"`
	// BaseRevision 来自首次取稿。
	BaseRevision string `json:"base_revision"`
}

// WorkbenchDraftRequest 一次按勾选顺序读取最多二十篇材料。
type WorkbenchDraftRequest struct {
	// Items 是预览或发送前要核对的底稿。
	Items []WorkbenchRef `json:"items" binding:"required,min=1,max=20,dive"`
}

// WorkbenchDraft 只返回准备 SEO 材料或发起纠错需要的字段。
type WorkbenchDraft struct {
	// WorkbenchKey 区分相同编号的不同来源。
	WorkbenchKey
	// BaseRevision 是真实编辑底稿版本。
	BaseRevision string `json:"base_revision"`
	// Subject 是页面标题或类目名。
	Subject string `json:"subject"`
	// Content 是原始正文或类目简介。
	Content string `json:"content"`
	// Title 是编辑器内的原始搜索标题。
	Title string `json:"title"`
	// Description 是编辑器内的原始搜索描述。
	Description string `json:"description"`
}
