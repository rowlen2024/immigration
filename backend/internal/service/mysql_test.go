package service

import (
	"log/slog"
	"path/filepath"
	"testing"

	"mygo-immigration/backend/internal/database"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/testdb"

	"gorm.io/gorm"
)

func openServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testdb.Open(t, testdb.Service)
	if logging.Logger == nil {
		logging.Logger = slog.Default()
		t.Cleanup(func() { logging.Logger = nil })
	}
	if err := database.RunMigrations(db, filepath.Join("..", "..", "database", "migrations")); err != nil {
		t.Fatal(err)
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}
