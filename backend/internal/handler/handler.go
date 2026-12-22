package handler

import (
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"

	"gorm.io/gorm"
)

type Handler struct {
	svc *service.Service
}

func New(db *gorm.DB, cfg *config.Config) *Handler {
	return NewWithServices(service.New(repository.New(db), cfg))
}

func NewWithServices(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}
