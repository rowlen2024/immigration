package model

import "time"

// SitemapResource 是项目、文章和案例共用的只读投影。
type SitemapResource struct {
	Slug      string     `json:"slug"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
	CreatedAt *time.Time `json:"created_at,omitempty"`
}
