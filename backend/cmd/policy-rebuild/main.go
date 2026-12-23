// 独立一次性工具。服务启动与 SQL 迁移不调用本命令。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/database"
	"mygo-immigration/backend/internal/repository"

	"mygo-immigration/backend/internal/service/policy"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	snapshots := flag.String("snapshots", "", "经审核的原文快照 JSONL 路径，可选")
	reviewer := flag.Uint64("reviewer", 0, "本次审核发布的有效用户 ID")
	confirm := flag.String("confirm", "", "已检查政策和所附快照，填写离线预览显示的完整摘要")
	target := flag.String("database", "", "确认将替换其政策资料的 DB_NAME")
	apply := flag.Bool("apply", false, "删除旧政策、历史与来源并发布最新清单，仅可执行一次")
	flag.Parse()
	if flag.NArg() != 0 {
		return errors.New("不支持额外参数")
	}
	plan, err := policy.PreparePolicyRebuild("../docs/plans/policy-seeds/current.json", *snapshots)
	if err != nil {
		return err
	}
	fmt.Println(plan.Summary())
	if !*apply {
		fmt.Println("离线预览完成，未连接数据库。确认摘要", plan.Confirmation())
		return nil
	}
	cfg := config.Load()
	for _, key := range []string{"DB_HOST", "DB_PORT", "DB_NAME", "DB_USER", "DB_PASSWORD"} {
		if os.Getenv(key) == "" {
			return fmt.Errorf("未配置 %s，拒绝使用默认数据库连接", key)
		}
	}
	if *reviewer == 0 || *target == "" || *target != cfg.DBName || *confirm != plan.Confirmation() {
		return errors.New("执行替换须提供 -reviewer、与 DB_NAME 一致的 -database 和已审核的 -confirm 摘要")
	}
	db, err := database.InitMySQL(cfg)
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := plan.Apply(ctx, repository.New(db).Policies, *reviewer, *confirm); err != nil {
		return err
	}
	fmt.Println("知识库已重建，受影响文章已标为待复核。")
	return nil
}
