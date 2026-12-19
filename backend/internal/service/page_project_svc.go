package service

import (
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
)

var ErrInvalidPageProjects = repository.ErrInvalidPageProjects

func (s *PageService) ListProjects(pageID uint64, req dto.PageProjectListRequest) ([]dto.AdminPageProject, int64, error) {
	rows, total, err := s.repo.FindNewsProjects(pageID, repository.PageProjectFilter{
		Linked: req.Linked, Name: req.Name, Page: req.Page, PerPage: req.PerPage,
	})
	if err != nil {
		return nil, 0, err
	}
	items := make([]dto.AdminPageProject, len(rows))
	for i := range rows {
		items[i] = dto.AdminPageProject{ProjectOption: projectOption(&rows[i]), Status: rows[i].Status}
	}
	return items, total, nil
}

func (s *PageService) AddProjects(pageID uint64, projectIDs []uint64) error {
	if pageID == 0 || len(projectIDs) == 0 {
		return ErrInvalidPageProjects
	}
	seen := make(map[uint64]bool, len(projectIDs))
	ids := make([]uint64, 0, len(projectIDs))
	for _, id := range projectIDs {
		if id == 0 {
			return ErrInvalidPageProjects
		}
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	return s.repo.AddNewsProjects(pageID, ids)
}
