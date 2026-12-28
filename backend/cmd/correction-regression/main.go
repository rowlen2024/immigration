//go:build correction_eval

// 仅在已核对的隔离 MySQL 实例上运行，按文章记录实际工具调用，不保存网关原始响应。
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"gorm.io/gorm/logger"
	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/config"
	ce "mygo-immigration/backend/internal/correctionengine"
	"mygo-immigration/backend/internal/database"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai/assistant"
	"mygo-immigration/backend/internal/service/correction"
)

type sample struct {
	ID                  uint64
	Title, SHA, Created string
}
type record struct {
	ID                        uint64
	SHA                       string
	Lines, After, Limits      []string
	Result                    ce.Result
	Calls, Tools, Web, Tokens int
	Seconds                   float64
	Error                     string
}

func main() {
	file := flag.String("manifest", "", "已发布原文清单")
	check := flag.Bool("check", false, "仅验底稿和可安全发送段落")
	host := flag.String("host", "", "隔离库主机")
	flag.Parse()
	if *host != "review-b583-mysql" || os.Getenv("DB_HOST") != *host {
		log.Fatal("仅允许预定隔离实例")
	}
	cfg := config.Load()
	db, err := database.InitMySQL(cfg)
	if err != nil {
		log.Fatal("连接失败")
	}
	db.Logger = logger.Discard
	repo := repository.New(db)
	s := assistant.New(repo.AI, cfg)
	m, err := repo.AI.Settings(false)
	if err != nil || !m.Enabled {
		log.Fatal("模型配置不可用")
	}
	var rows []sample
	data, err := os.ReadFile(*file)
	if err != nil || json.Unmarshal(data, &rows) != nil || len(rows) < 1 || len(rows) > 100 {
		log.Fatal("清单异常")
	}
	seen := map[uint64]bool{}
	for _, r := range rows {
		if seen[r.ID] || r.ID == 0 {
			log.Fatal("编号异常")
		}
		seen[r.ID] = true
	}
	var mu sync.Mutex
	out := json.NewEncoder(os.Stdout)
	work := make(chan sample)
	var wg sync.WaitGroup
	for i := 0; i < min(2, m.MaxConcurrent); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for x := range work {
				a := record{ID: x.ID, SHA: x.SHA}
				start := time.Now()
				ctx, cancel := context.WithTimeout(context.Background(), 14*time.Minute)
				err := func() error {
					p, e := repo.Page.WritingPage(ctx, x.ID, false)
					if e != nil || p.Title != x.Title || p.Status != "published" || p.PageType != "news" || fmt.Sprintf("%x", sha256.Sum256([]byte(p.Content))) != x.SHA {
						return errors.New("原文版本不一致")
					}
					lines, safe, limits, finish, e := correction.EvalDocument(p)
					if e != nil {
						return errors.New("正文预检失败")
					}
					a.Limits = limits
					if *check {
						return nil
					}
					a.Lines = lines
					in := ce.Input{Lines: safe, Date: time.Now().UTC().Add(8 * time.Hour).Format("2006-01-02"), Published: x.Created}
					res, e := ce.Run(ctx, in, func(ctx context.Context, system, user string, web bool) ([]byte, error) {
						for n := 0; n < 2; n++ {
							raw, tokens, e := s.CorrectionCall(ctx, 0, m.Version, system, user, web, func() error {
								if a.Calls >= 8 {
									return errors.New("超过单篇预算")
								}
								a.Calls++
								return nil
							})
							a.Tokens += tokens
							if e != nil {
								if ctx.Err() == nil && n == 0 && !(web && errors.Is(e, aigateway.ErrTimeout)) {
									time.Sleep(3 * time.Second)
									continue
								}
								return nil, fmt.Errorf("模型请求失败 %w", e)
							}
							if web {
								var result struct {
									Output []struct{ Type, Status string }
								}
								json.Unmarshal(raw, &result)
								a.Web++
								for _, t := range result.Output {
									if t.Type == "web_search_call" && t.Status == "completed" {
										a.Tools++
									}
								}
							}
							return raw, nil
						}
						return nil, errors.New("请求失败")
					})
					if e != nil {
						return e
					}
					a.Result, a.After, e = finish(res)
					return e
				}()
				cancel()
				a.Seconds = time.Since(start).Seconds()
				if err != nil {
					a.Error = err.Error()
				}
				mu.Lock()
				if err := out.Encode(a); err != nil {
					log.Fatal(err)
				}
				mu.Unlock()
			}
		}()
	}
	for _, x := range rows {
		work <- x
	}
	close(work)
	wg.Wait()
}
