package dto

type OptionPaginationRequest struct {
	Page    int `form:"page" binding:"omitempty,min=1"`
	PerPage int `form:"per_page" binding:"omitempty,min=1,max=500"`
}

type ProjectOptionRequest struct {
	OptionPaginationRequest
	Name string `form:"name"`
	// ID 按编号定位已保存的项目。
	ID *uint64 `form:"id"`
	// Slugs 按原始路径定位轮播项目或咨询双方，可重复传入。
	Slugs []string `form:"slug"`
	// Keyword 同时匹配项目名称和路径中的文字。
	Keyword string `form:"keyword"`
}

type CaseOptionRequest struct {
	OptionPaginationRequest
	ProjectID *uint64 `form:"project_id"`
	Name      string  `form:"name"`
}

type TestimonialOptionRequest struct {
	OptionPaginationRequest
	Nickname string `form:"nickname"`
}

type PageOptionRequest struct {
	OptionPaginationRequest
	PageType string `form:"page_type"`
	Title    string `form:"title"`
	Status   string `form:"status"`
}

type ProjectOption struct {
	ID   uint64 `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type CaseOption struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

type TestimonialOption struct {
	ID       uint64 `json:"id"`
	Nickname string `json:"nickname"`
	// ProjectName 是评价关联的项目名称，未关联项目时为空。
	ProjectName string `json:"project_name"`
}

type PageOption struct {
	ID    uint64 `json:"id"`
	Slug  string `json:"slug"`
	Title string `json:"title"`
}
