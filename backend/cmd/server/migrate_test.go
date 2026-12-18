package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrationFilesRejectsLegacyDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(migrationsDir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"000024_add_media_variants.up.sql", "000001_create_users.up.sql"} {
		if err := os.WriteFile(filepath.Join(migrationsDir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := migrationFiles(); err == nil {
			t.Fatalf("accepted incomplete migration directory after adding %s", name)
		}
	}
}

func TestMigrationFilesAcceptsBackend(t *testing.T) {
	t.Chdir("../..")
	if _, err := migrationFiles(); err != nil {
		t.Fatal(err)
	}
}
