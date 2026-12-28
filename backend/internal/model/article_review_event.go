package model

// ArticleReviewEvent 的 Digest 绑定保存稿，候选审查绑定其起始底稿。
// 时间使用 Unix 毫秒，避免部署时数据库时区影响按北京时间统计。
type ArticleReviewEvent struct {
	ID        uint64 `gorm:"primaryKey;autoIncrement"`
	PageID    uint64
	ActorID   uint64
	Digest    string
	Action    string
	Result    string
	Total     int
	Assessed  int
	Missing   int
	Detail    *string `gorm:"type:json" json:"-"` // 脱敏待核明细，仅在单事件接口按权限读取。
	CreatedAt int64   `gorm:"autoCreateTime:milli"`
}

func (ArticleReviewEvent) TableName() string { return "article_review_events" }
