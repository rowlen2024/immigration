package dto

// FAQItem 是搜索和 FAQ 列表共同使用的问答字段。
type FAQItem struct {
	ID        uint64  `json:"id"`
	Question  string  `json:"question"`
	Answer    string  `json:"answer"`
	ProjectID *uint64 `json:"project_id"`
	IsGlobal  bool    `json:"is_global"`
}

// FAQResponse is the API response struct for FAQ entries, including project info.
type FAQResponse struct {
	FAQItem
	ProjectName string `json:"project_name"`
	ProjectSlug string `json:"project_slug"`
	SortOrder   int    `json:"sort_order"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}
