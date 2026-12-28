//go:build correction_eval

// 仅用于隔离评测实例，按次预占系统用量，不启动服务、迁移或保存任务。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/database"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
)

type experiment struct {
	step   string
	brief  bool
	db     *repository.AIRepo
	client aigateway.Client
	limits ai.Limits
}

type action struct {
	Type    string   `json:"type"`
	Query   string   `json:"query,omitempty"`
	Queries []string `json:"queries,omitempty"`
	URL     string   `json:"url,omitempty"`
	Sources []source `json:"sources,omitempty"`
}

type source struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

// 有实际网址的搜索或读页才能证明本轮有联网记录，不能据此推定已读全文。
func (a action) usable() bool {
	switch a.Type {
	case "search":
		for _, s := range a.Sources {
			if strings.HasPrefix(s.URL, "https://") {
				return true
			}
		}
	case "open_page", "find_in_page":
		return strings.HasPrefix(a.URL, "https://")
	}
	return false
}

type answer struct {
	Model   string
	State   string
	Text    string
	Tools   []action
	Refs    []source
	Tokens  int
	Seconds float64
}

func decode(raw []byte) (answer, error) {
	var r struct {
		Status, Model string
		Usage         struct {
			Total int `json:"total_tokens"`
		}
		Output []struct {
			Type, Status string
			Action       action
			Content      []struct {
				Type, Text  string
				Annotations []source
			}
		}
	}
	if json.Unmarshal(raw, &r) != nil {
		return answer{}, aigateway.ErrResponse
	}
	a := answer{Model: r.Model, State: r.Status, Tokens: r.Usage.Total}
	for _, x := range r.Output {
		if x.Type == "web_search_call" && x.Status == "completed" && x.Action.usable() {
			a.Tools = append(a.Tools, x.Action)
		}
		if x.Type == "message" {
			for _, c := range x.Content {
				if c.Type == "output_text" {
					a.Text += c.Text
					a.Refs = append(a.Refs, c.Annotations...)
				}
			}
		}
	}
	if a.Text == "" {
		return a, aigateway.ErrResponse
	}
	return a, nil
}

func (e *experiment) call(system, user string) (answer, error) {
	return e.request(system, user, system == critique || e.step == "verify")
}

func (e *experiment) request(system, user string, chat bool) (answer, error) {
	var a answer
	m, err := e.db.Settings(false)
	if err != nil || !m.Enabled || !ai.ValidTimeout(m.TimeoutSeconds) || m.Protocol != "chat_completions" || m.MaxConcurrent < 1 || m.PerMinute < 1 {
		return a, ai.ErrDisabled
	}
	base, err := e.client.NormalizeTarget(m.Provider, m.BaseURL, m.UseProxy)
	if err != nil || base != m.BaseURL {
		return a, ai.ErrDisabled
	}
	token, err := (aigateway.Vault{Directory: "ai-secrets"}).Open(m.TokenCipher, ai.Target(m))
	if err != nil || ai.CheckVisibleSettings(m, token) != nil {
		return a, ai.ErrDisabled
	}
	for {
		release, err := e.limits.Acquire(0, m.MaxConcurrent, m.PerMinute)
		if err == nil {
			defer release()
			break
		}
		time.Sleep(max(time.Second, time.Until(e.limits.RetryAt(0))))
	}
	today := time.Now().UTC().Add(8 * time.Hour).Format("2006-01-02")
	ok, err := e.db.Reserve(0, today, m.PerDay)
	if err != nil {
		return a, errors.New("隔离库额度预占失败")
	}
	if !ok {
		return a, ai.ErrRateLimited
	}
	start := time.Now()
	req := ai.Request(m, token, system, user, true)
	ctx, cancel := context.WithTimeout(context.Background(), req.Timeout)
	defer cancel()
	if chat {
		result, callErr := e.client.Complete(ctx, req)
		err = callErr
		a.Text, a.Model, a.State = result.Content, m.Model, "chat"
		if result.Tokens != nil {
			a.Tokens = *result.Tokens
		}
	} else {
		raw, callErr := e.client.ResearchResponse(ctx, req)
		err = callErr
		if err == nil {
			a, err = decode(raw)
		}
	}
	a.Seconds = time.Since(start).Seconds()
	if strings.Contains(a.Text, token) {
		return answer{}, aigateway.ErrResponse
	}
	return a, err
}

func run() error {
	dbhost := flag.String("eval-db-host", "", "确认隔离的 MySQL 主机名，必须以 review- 开头")
	input := flag.String("sample", "", "只核对与隔离库一致的已发布原文样本 JSON")
	step := flag.String("step", "", "第二阶段 discover、deepen、verify，B 组 direct、edit。留空沿用第一阶段")
	brief := flag.Bool("brief", false, "限定 B 组检索及输出长度")
	check := flag.Bool("check", false, "只核对原文指纹与外发边界")
	probe := flag.Bool("probe", false, "用中性公开问题计费探测一次联网能力")
	flag.Parse()
	if *brief && *step != "direct" && *step != "edit" {
		return errors.New("紧凑模式仅供直接纠错或校稿使用")
	}
	switch *step {
	case "":
	case "discover", "deepen", "verify", "direct", "edit":
		if *input == "" || *probe {
			return errors.New("分步运行需要样本")
		}
	default:
		return errors.New("未知评测步骤")
	}
	if !strings.HasPrefix(*dbhost, "review-") || os.Getenv("DB_HOST") != *dbhost || flag.NArg() != 0 {
		return errors.New("请确认隔离评测实例")
	}
	db, err := database.InitMySQL(config.Load())
	if err != nil {
		return errors.New("评测数据库连接失败")
	}
	pool, err := db.DB()
	if err != nil {
		return errors.New("评测连接池失败")
	}
	defer pool.Close()
	e := experiment{db: repository.New(db).AI.ForRequest(context.Background()), client: aigateway.NewClient(os.Getenv("AI_OPENAI_PROXY_URL"), os.Getenv("AI_SUB2API_INTERNAL_BASE_URL"))}
	e.step = *step
	e.brief = *brief
	if *input != "" && !*probe {
		return e.runSample(db, *input, *check)
	}
	if *check || !*probe || *input != "" {
		return errors.New("请明确指定样本或单独使用 -probe")
	}
	resp, err := e.call("你是公开资料检索助手。必须实际联网访问官方文件。", "查阅联合国官网，回答联合国宪章何日生效，附官方来源URL及英文原文短引。")
	if err != nil {
		return err
	}
	if resp.State != "completed" || len(resp.Tools) == 0 {
		return errors.New("渠道未返回完整的工具调用事件")
	}
	return json.NewEncoder(os.Stdout).Encode(resp)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
