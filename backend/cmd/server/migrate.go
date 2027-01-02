package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/database"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"

	"github.com/spf13/cobra"
	"gorm.io/gorm"
)

const migrationsDir = "./database/migrations"

func init() {
	var check bool
	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "应用 SQL 迁移，或只读检查迁移记录和数据库结构",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			files, err := migrationFiles()
			if err != nil {
				return err
			}
			cfg := config.Load()
			logging.Init(cfg.LogLevel)
			db, err := database.InitMySQL(cfg)
			if err != nil {
				return err
			}
			pool, err := db.DB()
			if err != nil {
				return err
			}
			defer pool.Close()
			if err := prepareDatabase(db, files, check); err != nil {
				return err
			}
			cmd.Println("数据库迁移记录已核对")
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "只读检查待执行的 SQL、关键列、索引、外键和配置快照")
	rootCmd.AddCommand(cmd)
}

// migrationFiles 在连接数据库前核对后端迁移目录，防止误用旧脚本。
func migrationFiles() ([]string, error) {
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, file := range entries {
		if file.Type().IsRegular() && strings.HasSuffix(file.Name(), ".up.sql") {
			files = append(files, file.Name())
		}
	}
	for _, required := range []string{
		"000001_create_users.up.sql", "000033_add_media_variants.up.sql",
		"000034_add_ai_permissions.up.sql", "000035_create_ai_model_settings.up.sql",
		"000036_create_ai_daily_usage.up.sql", "000037_create_ai_skills.up.sql",
		"000038_add_ai_body_permission.up.sql", "000039_create_ai_policies.up.sql",
		"000040_add_ai_use_proxy.up.sql",
		"000041_add_ai_writing_skills.up.sql", "000042_add_page_policy_refs.up.sql",
		"000043_create_policy_sources.up.sql",
		"000044_remove_legacy_ai_skills.up.sql",
		"000045_policy_knowledge.up.sql",
		"000046_policy_automation.up.sql",
		"000047_remove_policy_verifications.up.sql",
		"000048_create_ai_policy_settings.up.sql",
		"000049_create_site_settings.up.sql",
		"000050_site_permissions.up.sql",
		"000051_page_policy_body_digest.up.sql",
		"000052_article_review_events.up.sql",
		"000053_policy_discovery.up.sql",
		"000054_article_review_detail.up.sql",
		"000055_article_corrections.up.sql",
		"000056_correction_page_scope.up.sql",
		"000057_retire_article_rewriting.up.sql",
		"000058_retire_article_creation.up.sql",
		"000059_deduplicate_indexes_and_foreign_keys.up.sql",
		"000060_align_legacy_schema.up.sql",
		"000061_remove_model_settings_version.up.sql",
		"000062_policy_correction_skill.up.sql",
		"000063_policy_full_text_draft.up.sql",
		"000064_model_reasoning_effort.up.sql",
		"000065_seo_skill_instructions.up.sql",
		"000066_operation_logs_permission.up.sql",
	} {
		if !slices.Contains(files, required) {
			return nil, fmt.Errorf("%s 缺少 %s，请在后端工作目录运行并检查迁移文件", migrationsDir, required)
		}
	}
	return files, nil
}

// prepareDatabase 统一服务启动和命令行入口，写库只执行未登记的 SQL 迁移。
func prepareDatabase(db *gorm.DB, files []string, checkOnly bool) error {
	if !checkOnly {
		if err := database.RunMigrations(db, migrationsDir); err != nil {
			return err
		}
	}
	var applied []string
	if err := db.Table("migrations").Pluck("name", &applied).Error; err != nil {
		return err
	}
	done := make(map[string]bool, len(applied))
	for _, name := range applied {
		done[name] = true
	}
	for _, file := range files {
		if !done[file] {
			return fmt.Errorf("未执行迁移 %s，请先运行 server migrate", file)
		}
	}
	if err := database.CheckSchema(db); err != nil {
		return err
	}
	for _, field := range []struct{ table, column string }{
		{"ai_policy_settings", "revision"}, {"ai_policy_settings", "config_value"}, {"ai_policy_settings", "updated_at"},
		{"site_settings", "revision"}, {"site_settings", "config_value"}, {"site_settings", "updated_at"},
		{"media", "variants"}, {"project_categories", "guide_questions"},
		{"ai_model_settings", "token_cipher"}, {"ai_model_settings", "use_proxy"}, {"ai_model_settings", "reasoning_effort"},
		{"ai_skill_versions", "legacy_instructions"}, {"ai_daily_usage", "calls"},
		{"ai_skills", "active_version"}, {"ai_skill_versions", "rules"},
		{"ai_policies", "id"}, {"ai_policy_versions", "version"}, {"ai_policy_events", "id"},
		{"page_policy_refs", "saved_digest"}, {"page_policy_refs", "body_digest"}, {"ai_policy_sources", "id"}, {"ai_policy_source_checks", "id"},
		{"ai_correction_tasks", "checkpoint"}, {"ai_correction_tasks", "base_revision"},
		{"ai_correction_tasks", "requires_projects"},
		{"ai_correction_tasks", "correction_skill_version"},
		{"ai_correction_reports", "body"}, {"ai_correction_findings", "decision"}, {"ai_correction_evidence", "excerpt"},
		{"ai_policy_monitor_schedule", "next_at"}, {"ai_policy_sources", "confirmed_digest"}, {"ai_policy_source_links", "source_id"},
		{"ai_policy_research", "fingerprint"},
		{"ai_policies", "maintenance_paused"}, {"ai_policy_sources", "intake"}, {"ai_policy_maintenance", "system_verified"}, {"ai_policy_intakes", "source_id"},
		{"ai_policy_intakes", "queued_revision"}, {"ai_policy_intakes", "discovery_queue"},
	} {
		if !db.Migrator().HasColumn(field.table, field.column) {
			return fmt.Errorf("缺失或无法读取 %s.%s", field.table, field.column)
		}
	}
	// 启动即执行监测。先按实际读取逻辑核对两份快照，禁止丢行或损坏配置随服务上线。
	return service.CheckSettings(context.Background(), repository.New(db))
}
