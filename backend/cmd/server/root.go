package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/database"
	"mygo-immigration/backend/internal/handler"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/router"
	"mygo-immigration/backend/internal/service"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "server",
	Short: "MyGo Immigration 服务",
	Long:  "MyGo 移民后台服务，默认启动 HTTP Server。使用 server <subcommand> 执行其他操作。",
	Run:   runServer,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func runServer(cmd *cobra.Command, args []string) {
	files, err := migrationFiles()
	if err != nil {
		log.Fatalf("Invalid migrations directory: %v", err)
	}
	cfg := config.Load()
	logging.Init(cfg.LogLevel)

	db, err := database.InitMySQL(cfg)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	mode := os.Getenv("MIGRATION_MODE")
	if mode != "" && mode != "auto" && mode != "check" {
		log.Fatalf("Unknown MIGRATION_MODE %q, expected auto or check", mode)
	}
	if err := prepareDatabase(db, files, mode == "check"); err != nil {
		log.Fatalf("Failed to prepare database: %v", err)
	}

	// 后台试连、编辑器和政策自动核验共享模型网关与按用户隔离的计量。
	services := service.New(repository.New(db), cfg)
	r := router.SetupWithHandler(handler.NewWithServices(services), cfg)
	monitor, stopMonitor := context.WithCancel(context.Background())
	defer stopMonitor()
	go services.Policies.RunMonitor(monitor, services.AI.AssessOfficial)
	go services.Corrections.Run(monitor)
	go services.OperationLogs.RunCleanup(monitor)

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", cfg.ServerPort),
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		fmt.Printf("Server listening on :%s\n", cfg.ServerPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	stopMonitor()

	log.Println("Shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server exited gracefully")
}
