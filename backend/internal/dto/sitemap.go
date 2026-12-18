package dto

import "mygo-immigration/backend/internal/model"

type SitemapResources struct {
	Projects []model.SitemapResource `json:"projects"`
	Pages    []model.SitemapResource `json:"pages"`
	Cases    []model.SitemapResource `json:"cases"`
}
