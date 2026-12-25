package dto

// ReviewCounts 全文审查和仅 SEO 复核单独计数。区间涉及文章按页面编号去重。
type ReviewCounts struct {
	Attempts int64 `json:"attempts"`
	Articles int64 `json:"articles"`
	Approved int64 `json:"approved"`
	Evidence int64 `json:"evidence"`
	Revise   int64 `json:"revise"`
	SEO      int64 `json:"seo"`
}

type DailyReviews struct {
	Date string `json:"date"`
	ReviewCounts
}

type ReviewMetrics struct {
	Total ReviewCounts   `json:"total"`
	Days  []DailyReviews `json:"days"`
}
