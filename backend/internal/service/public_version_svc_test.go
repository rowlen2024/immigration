package service

import (
	"testing"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/repository"
)

func TestPublicVersionRegistration(t *testing.T) {
	svc := New(&repository.Repository{}, &config.Config{})
	for _, prefix := range []string{
		"public:projects:list", "public:project-regions", "public:project:", "public:compare:",
		"public:project-categories:list", "public:project-categories:detail:",
		"public:faqs:list", "public:faqs:projects", "public:cases:list", "public:case:",
		"public:pages:list", "public:page:", "public:lawyers:list", "public:testimonials:list",
		"public:site-config", "public:home", "public:navigation:",
	} {
		if svc.PublicVersion.registry.resolvers[prefix] == nil {
			t.Errorf("缺少公开数据版本注册 %q", prefix)
		}
	}
}

func TestPublicVersionRegistryResolve(t *testing.T) {
	reg := NewPublicVersionRegistry()
	base := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)

	reg.Register("public:project:", func(key string) (repository.PublicVersion, error) {
		return repository.PublicVersion{UpdatedAt: base, Count: int64(len(key))}, nil
	})
	reg.Register("public:project:special", func(string) (repository.PublicVersion, error) {
		return repository.PublicVersion{UpdatedAt: base.Add(time.Hour), Count: 1}, nil
	})

	got, err := reg.Resolve([]string{
		"public:project:eb5",
		"public:project:special",
		"public:unknown",
	})
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}

	if _, ok := got["public:unknown"]; ok {
		t.Fatal("unknown key should not be returned")
	}
	if got["public:project:eb5"] != "2026-06-20T12:00:00Z:18" {
		t.Fatalf("unexpected project version: %s", got["public:project:eb5"])
	}
	if got["public:project:special"] != "2026-06-20T13:00:00Z:1" {
		t.Fatalf("longest prefix resolver was not used: %s", got["public:project:special"])
	}
}
