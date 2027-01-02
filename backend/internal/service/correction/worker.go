package correction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/aigateway"
	ce "mygo-immigration/backend/internal/correctionengine"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/skills"
	"mygo-immigration/backend/internal/service/snapshot"
)

const (
	lease    = 45 * time.Second
	maxCalls = 8
)

var errBudget = errors.New("达到单篇纠错请求上限")
var errStale = errors.New("底稿或模型配置已有更新")

// Run 与服务器共用取消信号。进程退出时保留断点，下一次领取时重新验证权限。
func (s *Service) Run(ctx context.Context) {
	go s.consume(ctx)
	s.consume(ctx)
}
func (s *Service) consume(ctx context.Context) {
	for ctx.Err() == nil {
		t, err := s.repo.Corrections(ctx).Claim(uuid.NewString(), time.Now(), lease)
		if err == nil {
			s.execute(ctx, t)
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) && ctx.Err() == nil {
			slog.Warn("读取政策纠错队列失败")
		}
		timer := time.NewTimer(5 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-s.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}
func (s *Service) execute(parent context.Context, t model.CorrectionTask) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Minute)
	defer cancel()
	defer func() {
		if recover() != nil {
			slog.Error("纠错任务中断", "task_id", t.ID)
			s.fail(parent, t, ce.ErrFormat)
		}
	}()
	go func() {
		timer := time.NewTicker(5 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				if e := s.repo.Corrections(ctx).Renew(t, time.Now().Add(lease)); e != nil {
					cancel()
					return
				}
			}
		}
	}()
	if err := s.process(ctx, t); err != nil && parent.Err() == nil {
		s.fail(parent, t, err)
	}
}

func (s *Service) fail(ctx context.Context, t model.CorrectionTask, cause error) {
	status, stage, msg := failure(cause)
	err := s.repo.Corrections(ctx).Finish(t, status, stage, msg, nil, nil)
	if err != nil && !errors.Is(err, repository.ErrCorrectionConflict) {
		slog.Warn("写入纠错失败状态异常", "task_id", t.ID)
	}
}

// failure 将网关、协议和计量故障转换为可展示的提示，不回显原始错误。
func failure(cause error) (string, string, string) {
	status, stage, msg := "failed", "核查未完成", "联网核查未完成，请稍后重试。"
	var issue *ai.Error
	switch {
	case errors.Is(cause, errStale) || errors.Is(cause, ai.ErrConflict) || errors.Is(cause, notFound):
		status, stage, msg = "expired", "版本过期", "文章或模型设置已更新，请重新发起纠错。"
	case errors.Is(cause, ce.ErrWeb):
		msg = "此渠道未返回有效的联网检索记录，请核对模型联网能力。"
	case errors.Is(cause, ce.ErrInput):
		msg = "无法安全发送核查材料，本轮已停止。"
	case errors.Is(cause, ce.ErrFormat):
		msg = "模型回复不完整，未生成可用改稿，请重试。"
	case errors.Is(cause, errBudget):
		msg = "已达到本次任务的请求上限，尚未完成全文复核。"
	case errors.Is(cause, aigateway.ErrTimeout) || errors.Is(cause, context.DeadlineExceeded):
		msg = fmt.Sprintf("模型请求或全文核查超时，请核对模型设置和渠道状态。当前支持的单次请求上限为 %d 秒。", ai.MaxTimeoutSeconds)
	case errors.Is(cause, aigateway.ErrBusy):
		msg = "模型渠道暂时限流，请减少同时试跑的文章数量，稍后重试。"
	case errors.Is(cause, aigateway.ErrAuth):
		msg = "模型渠道鉴权失败，请核对后台的模型设置。"
	case errors.Is(cause, aigateway.ErrRejected):
		msg = "渠道未接受本次请求，请确认模型支持联网检索。"
	case errors.As(cause, &issue):
		msg = issue.Message
	}
	return status, stage, msg
}

// 复核账号、底稿和启用状态。切换连接时由保存事务撤销旧任务租约。
func (s *Service) check(ctx context.Context, t model.CorrectionTask) (model.Page, error) {
	projects, err := s.access(ctx, t.UserID)
	if err != nil {
		return model.Page{}, err
	}
	if t.RequiresProjects && !projects {
		return model.Page{}, forbidden
	}
	p, linked, err := article(s.repo.Corrections(ctx), t.PageID, projects, false)
	if err != nil {
		return p, err
	}
	m, err := s.repo.AI.ForRequest(ctx).Settings(false)
	if err != nil {
		return p, err
	}
	if linked != t.RequiresProjects || snapshot.Page(p) != t.BaseRevision || !m.Enabled {
		return p, errStale
	}
	return p, nil
}

type stepCache map[string][]byte

func retryable(err error) bool {
	return errors.Is(err, aigateway.ErrTimeout) || errors.Is(err, aigateway.ErrTransport) || errors.Is(err, aigateway.ErrUpstream) || errors.Is(err, aigateway.ErrBusy)
}
func (s *Service) caller(t model.CorrectionTask, cache stepCache) ce.Call {
	return s.stepCaller(t.UserID, t.Calls, cache, callSteps{
		check: func(ctx context.Context) error {
			_, err := s.check(ctx, t)
			return err
		},
		reserve: func(ctx context.Context, stage string) error {
			return s.repo.Corrections(ctx).Reserve(t, maxCalls, stage)
		},
		// 正式任务沿用原有计量字段，不单独保存日额度登记数。
		charged: func(context.Context) error { return nil },
		received: func(ctx context.Context, tokens int, next string) error {
			// 只有正式任务需要把步骤缓存加密后写入断点。
			payload, err := json.Marshal(cache)
			if err != nil {
				return err
			}
			sealed, err := s.vault.Seal(string(payload), binding(t, "checkpoint"), false)
			if err != nil {
				return err
			}
			return s.repo.Corrections(ctx).Checkpoint(t, sealed, tokens, next)
		},
	})
}

// callSteps 分离正式任务的断点保存和技能测试的即时进度反馈，复用同一请求预算、重试和缓存协议。
type callSteps struct {
	// check 在等待账号并发前后复查授权及底稿。
	check func(context.Context) error
	// reserve 预占任务预算并确认租约。
	reserve func(context.Context, string) error
	// charged 在日额度获批后登记实际次数。
	charged func(context.Context) error
	// received 处理本次响应的用量及下一步进度。
	received func(context.Context, int, string) error
}

// stepCaller 每次审核独立计数，系统指令和输入共同决定断点能否命中。
func (s *Service) stepCaller(uid uint64, spent int, cache stepCache, steps callSteps) ce.Call {
	return func(ctx context.Context, system, user string) ([]byte, error) {
		key := fmt.Sprintf("%x", snapshot.Digest([]any{"policy-full-text", system, user}))
		if raw, ok := cache[key]; ok {
			return raw, nil
		}
		stage := "通读全文并按需查证"
		supplement := aigateway.IsEvidenceOnly(ctx)
		if supplement {
			stage = "核对补读的官方原文"
		}
		for attempt := 0; attempt < 2; attempt++ {
			if spent >= maxCalls {
				if supplement {
					return nil, ce.ErrSupplementUnavailable
				}
				return nil, errBudget
			}
			if err := steps.check(ctx); err != nil {
				return nil, err
			}
			data, tokens, err := s.models.CorrectionCall(ctx, uid, system, user, func() error {
				if e := steps.check(ctx); e != nil {
					return e
				}
				// 此处只预占任务预算，账号日额度获批后才会向模型发出请求。
				spent++
				return steps.reserve(ctx, stage)
			}, func() error { return steps.charged(ctx) })
			if err != nil {
				if supplement {
					if errors.Is(err, ai.ErrRateLimited) {
						return nil, ce.ErrSupplementUnavailable
					}
					return nil, err
				}
				if !retryable(err) || attempt > 0 || errors.Is(err, aigateway.ErrTimeout) {
					return nil, err
				}
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(3 * time.Second):
				}
				continue
			}
			cache[key] = data
			next := "校验原文位置与检索记录"
			if e := steps.received(ctx, tokens, next); e != nil {
				return nil, e
			}
			return data, nil
		}
		return nil, errBudget
	}
}

// boundRules 从不可变版本恢复审核规则，禁止切换到当前生效版本。
func (s *Service) boundRules(ctx context.Context, version uint64) (string, error) {
	v, err := s.repo.AI.ForRequest(ctx).Version(skills.Correction, version)
	if err != nil {
		return "", ai.ErrCorrectionSkill
	}
	return ai.CorrectionRules(v)
}

func (s *Service) process(ctx context.Context, t model.CorrectionTask) error {
	if t.Attempts > 3 {
		return errBudget
	}
	p, err := s.check(ctx, t)
	if err != nil {
		return err
	}
	if t.CorrectionSkillVersion == nil {
		return ai.ErrCorrectionSkill
	}
	rules, err := s.boundRules(ctx, *t.CorrectionSkillVersion)
	if err != nil {
		return err
	}
	doc, err := parse(p.Title, p.Content)
	if err != nil {
		return err
	}
	lines, limits, err := doc.masked()
	if err != nil {
		return err
	}
	cache := stepCache{}
	if len(t.Checkpoint) > 0 {
		raw, e := s.vault.Open(t.Checkpoint, binding(t, "checkpoint"))
		if e != nil || json.Unmarshal([]byte(raw), &cache) != nil || cache == nil {
			return ai.ErrConflict
		}
	}
	in := ce.Input{
		Rules:     rules,
		Lines:     lines,
		Date:      t.CreatedAt.In(zone).Format("2006-01-02"),
		Published: p.CreatedAt.In(zone).Format("2006-01-02"),
	}
	res, err := ce.Run(ctx, in, s.caller(t, cache))
	if err != nil {
		return err
	}
	res = doc.vetted(res)
	after, _, err := doc.apply(res.Findings)
	if err != nil {
		return err
	}
	body := Body{Lines: doc.lines, After: after, Limits: append(append([]string{}, limits...), res.Limits...)}
	raw, err := encodeReport(body, res.Findings)
	if err != nil {
		return err
	}
	sealed, err := s.vault.Seal(string(raw), binding(t, "report"), false)
	if err != nil {
		return err
	}
	status, stage := "completed", "核查完成，未发现明确错误"
	if len(res.Findings) > 0 {
		stage = "已生成修改建议"
	}
	if res.Partial || len(body.Limits) > 0 {
		status, stage = "partial", fmt.Sprintf("%d 项未核实", len(body.Limits))
	}
	if _, err = s.check(ctx, t); err != nil {
		return err
	}
	return s.repo.Corrections(ctx).Tx(func(tx *repository.CorrectionRepo) error {
		current, linked, e := tx.Page(t.PageID, true)
		if e != nil {
			return e
		}
		if linked != t.RequiresProjects || snapshot.Page(current) != t.BaseRevision {
			return errStale
		}
		return tx.Finish(t, status, stage, "", sealed, storeFindings(t, res.Findings))
	})
}
