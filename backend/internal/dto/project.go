package dto

import (
	"time"

	"mygo-immigration/backend/internal/model"
)

// ProjectListRequest 项目列表查询请求
type ProjectListRequest struct {
	PaginationRequest
	Name    string `form:"name"`
	Country string `form:"country"`
	Status  string `form:"status"`
}

// ProjectCard is shared by public project lists and category members.
type ProjectCard struct {
	ID                 uint64                            `json:"id"`
	Name               string                            `json:"name"`
	Slug               string                            `json:"slug"`
	Country            string                            `json:"country"`
	FlagEmoji          string                            `json:"flag_emoji"`
	Tagline            string                            `json:"tagline"`
	OverviewText       string                            `json:"overview_text"`
	InvestmentAmount   string                            `json:"investment_amount"`
	ProcessingPeriod   string                            `json:"processing_period"`
	TargetCrowd        string                            `json:"target_crowd"`
	CoverImage         string                            `json:"cover_image"`
	CoverImageVariants map[string]model.ImageVariantInfo `json:"cover_image_variants,omitempty"`
}

type ProjectListItem struct {
	ProjectCard
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// DashboardStats holds admin dashboard statistics.
type DashboardStats struct {
	TotalProjects int64   `json:"totalProjects"`
	TotalPages    int64   `json:"totalPages"`
	TotalLeads    int64   `json:"totalLeads"`
	TotalCases    int64   `json:"totalCases"`
	UnreadLeads   int64   `json:"unreadLeads"`
	Trends        []Trend `json:"trends"`
}

// Trend represents a single metric's month-over-month trend.
type Trend struct {
	Key       string `json:"key"`
	Direction string `json:"direction"`
	Percent   int    `json:"percent"`
	Label     string `json:"label"`
}

// CompareRow represents a single comparison row.
type CompareRow struct {
	Label  string     `json:"label"`
	Values []string   `json:"values"`
	Items  [][]string `json:"items,omitempty"`
}

// CompareResult holds the full comparison output.
type CompareResult struct {
	Projects []CompareProject `json:"projects"`
	Rows     []CompareRow     `json:"rows"`
}

// CompareProject holds minimal project info for the comparison header.
type CompareProject struct {
	Title string `json:"title"`
	Slug  string `json:"slug"`
}
