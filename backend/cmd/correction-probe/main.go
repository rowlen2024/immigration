// 仅供部署验收。固定合成问题，不接受文章或提示词，不创建纠错任务。
// 按系统账号 0 计入模型日额度。任何错误均不输出数据库详情、正文或模型原始响应。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"gorm.io/gorm/logger"
	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/config"
	ce "mygo-immigration/backend/internal/correctionengine"
	"mygo-immigration/backend/internal/database"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/assistant"
	"mygo-immigration/backend/internal/service/ai/skills"
)

func main() {
	model := flag.String("confirm-model", "", "显式确认当前模型 ID 并同意最多三次计费请求")
	flag.Parse()
	if flag.NArg() != 0 || *model == "" {
		flag.Usage()
		os.Exit(2)
	}
	if !probe(*model) {
		os.Exit(1)
	}
}
func probe(model string) bool {
	cfg := config.Load()
	db, err := database.InitMySQL(cfg)
	if err != nil {
		fmt.Println("连接失败")
		return false
	}
	db.Logger = logger.Discard
	pool, err := db.DB()
	if err != nil {
		return false
	}
	defer pool.Close()
	repo := repository.New(db)
	m, err := repo.AI.Settings(false)
	if err != nil || !m.Enabled || m.Model != model {
		fmt.Println("渠道未启用或模型 ID 不符")
		return false
	}
	s := assistant.New(repo.AI, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	day := time.Now().UTC().Add(8 * time.Hour).Format("2006-01-02")
	versions, err := repo.AI.ForRequest(ctx).ActiveSkillRules([]string{skills.Correction})
	if err != nil || len(versions) != 1 {
		fmt.Println(ai.ErrCorrectionSkill)
		return false
	}
	rules, err := ai.CorrectionRules(versions[0])
	if err != nil {
		fmt.Println(err)
		return false
	}
	fmt.Printf("政策纠错 v%d\n", versions[0].Version)
	input := ce.Input{
		Rules:     rules,
		Lines:     []string{"香港入境政策问答", "香港高端人才通行证计划的 A 类申请人，紧接申请前一年的全年收入门槛是 25 万港元。"},
		Date:      day,
		Published: day,
	}
	calls, tools, checks := 0, 0, 0
	result, err := ce.Run(ctx, input, func(ctx context.Context, system, user string, web bool) ([]byte, error) {
		raw, _, e := s.CorrectionCall(ctx, 0, system, user, web, func() error {
			current, err := repo.AI.Settings(false)
			if err != nil || !ai.SameConnection(m, current) || calls >= 3 {
				return context.Canceled
			}
			calls++
			return nil
		}, func() error { return nil })
		if e != nil {
			return nil, e
		}
		if !web {
			checks++
			return raw, nil
		}
		var env struct {
			Output []struct{ Type, Status string }
		}
		if json.Unmarshal(raw, &env) != nil {
			return nil, ce.ErrFormat
		}
		for _, item := range env.Output {
			if item.Type == "web_search_call" && item.Status == "completed" {
				tools++
			}
		}
		return raw, nil
	})
	fmt.Printf("请求=%d 联网事件=%d 校稿=%d 有引文建议=%d 限制=%d\n", calls, tools, checks, len(result.Findings), len(result.Limits))
	if err != nil {
		for _, known := range []error{aigateway.ErrTarget, aigateway.ErrAuth, aigateway.ErrBusy, aigateway.ErrTimeout, aigateway.ErrTransport, aigateway.ErrUpstream, aigateway.ErrRejected, aigateway.ErrResponse, ce.ErrWeb, ce.ErrFormat, ce.ErrInput, context.DeadlineExceeded} {
			if errors.Is(err, known) {
				fmt.Println(known)
				break
			}
		}
		return false
	}
	return tools > 0 && checks > 0 && len(result.Findings) > 0 && len(result.Findings[0].Sources) > 0
}
