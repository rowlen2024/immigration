package service

import (
	"fmt"

	"mygo-immigration/backend/internal/model"
)

// writingRevision 独立绑定整个编辑底稿，封面、状态和排序仍参与并发检查。
func writingRevision(p model.Page) string {
	p.CoverImageVariants, p.Projects = nil, nil
	return fmt.Sprintf("%x", factDigest(p))
}
