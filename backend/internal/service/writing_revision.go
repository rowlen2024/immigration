package service

import (
	"fmt"
	"mygo-immigration/backend/internal/model"
)

// 发布状态、排序和封面变更不改变正文的审核结论。
func writingPageDigest(p *model.Page) [32]byte {
	return factDigest([]string{p.PageType, p.Title, p.Content, p.MetaTitle, p.MetaDescription})
}

func writingRevision(p model.Page) string {
	p.CoverImageVariants, p.Projects = nil, nil
	return fmt.Sprintf("%x", factDigest(p))
}
