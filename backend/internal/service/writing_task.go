package service

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/seo"
)

type writingStore struct {
	mu    sync.Mutex
	tasks map[string]*writingTask
}
type writingTask struct {
	mu               sync.Mutex
	id, client       string
	owner            uint64
	digest           [32]byte
	created, expires time.Time
	flow             writingFlow
	work             writingWork
	stop             context.CancelFunc
	reason           string
	adoption         *dto.WritingAdoption
	verifiedUntil    time.Time
	saved            bool
}

func (t *writingTask) touch() {
	t.expires = time.Now().Add(30 * time.Minute)
	if end := t.created.Add(2 * time.Hour); end.Before(t.expires) {
		t.expires = end
	}
}
func (store *writingStore) sweep() {
	store.mu.Lock()
	defer store.mu.Unlock()
	for id, t := range store.tasks {
		if t.mu.TryLock() {
			if !time.Now().Before(t.expires) {
				delete(store.tasks, id)
			}
			t.mu.Unlock()
		}
	}
	if len(store.tasks) > 0 {
		time.AfterFunc(time.Minute, store.sweep)
	}
}
func (store *writingStore) insert(t *writingTask) (*writingTask, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	count := 0
	for _, item := range store.tasks {
		if item.owner != t.owner {
			continue
		}
		if item.client == t.client {
			if t.digest != item.digest {
				return nil, aiConflict
			}
			return item, nil
		}
		count++
	}
	// 允许一批 20 篇及编辑器中的任务，避免无界持有含正文的会话。
	if count >= 32 || len(store.tasks) >= 256 {
		return nil, aiRateLimited
	}
	if len(store.tasks) == 0 {
		store.tasks = make(map[string]*writingTask)
		time.AfterFunc(time.Minute, store.sweep)
	}
	store.tasks[t.id] = t
	return t, nil
}
func (s *Service) lockWriting(ctx context.Context, uid uint64, id string) (*writingTask, error) {
	store := &s.AI.writing
	store.mu.Lock()
	t := store.tasks[id]
	store.mu.Unlock()
	if t == nil || uid == 0 || uid != t.owner {
		return nil, aiNotFound
	}
	t.mu.Lock()
	if !time.Now().Before(t.expires) {
		t.mu.Unlock()
		return nil, aiNotFound
	}
	if err := s.writingAccess(ctx, uid, t.work.in); err != nil {
		t.mu.Unlock()
		return nil, err
	}
	t.touch()
	return t, nil
}

func (t *writingTask) view() dto.WritingTask {
	f, w := t.flow, t.work
	out := dto.WritingTask{TaskID: t.id, Revision: strconv.FormatUint(f.revision, 10), Part: f.part, Stage: f.stage, State: f.state, Budget: f.budget, Calls: f.calls, Reason: t.reason, ExpiresAt: t.expires}
	if !f.resumeAt.IsZero() {
		out.ResumeAt = &f.resumeAt
	}
	if f.state == "cancelled" {
		return out
	}
	out.BodyApproved = f.approved
	out.ArticleTitle = w.title
	for _, batch := range w.candidate {
		out.Blocks = append(out.Blocks, batch...)
	}
	out.Checks, out.Changes, out.Coverage, out.SEO = w.checks, w.changes, w.coverage, w.seo
	out.Issues = append(slices.Clone(w.gaps), w.issues...)
	if w.coverage == nil {
		out.Issues = append(out.Issues, w.questionDiagnostics(false)...)
	}
	out.Evidence = w.evidence()
	return out
}
func (s *Service) StartWriting(ctx context.Context, uid uint64, in dto.WritingInput) (dto.WritingTask, error) {
	var empty dto.WritingTask
	if in.PartCount == 0 {
		in.PartCount = 1
	}
	if err := validateWritingInput(in); err != nil {
		return empty, err
	}
	flow, err := newWritingFlow(in.Mode, in.PartCount, in.Budget)
	if err != nil {
		return empty, err
	}
	w := writingWork{in: in, candidate: make([][]dto.WritingBlock, in.PartCount)}
	if in.Mode == "optimize" {
		w.original = [][]dto.WritingBlock{in.Blocks}
	}
	if in.PartCount > 1 {
		flow.state = "uploading"
	}
	if seo.Sensitive(w.article()) {
		return empty, aiBlocked
	}
	if _, err = s.writingRun(ctx, uid, &w, flow.stage); err != nil {
		return empty, err
	}
	t := &writingTask{owner: uid, id: uuid.NewString(), client: in.ClientRequestID, digest: factDigest(in), created: time.Now(), work: w, flow: flow}
	t.touch()
	actual, err := s.AI.writing.insert(t)
	if err != nil {
		return empty, err
	}
	if t != actual {
		return s.GetWriting(ctx, uid, actual.id)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.view(), nil
}
func (s *Service) GetWriting(ctx context.Context, uid uint64, id string) (dto.WritingTask, error) {
	t, err := s.lockWriting(ctx, uid, id)
	if err != nil {
		return dto.WritingTask{}, err
	}
	defer t.mu.Unlock()
	if t.flow.state != "cancelled" {
		if _, err := s.writingRun(ctx, uid, &t.work, t.flow.stage); err != nil {
			return dto.WritingTask{}, err
		}
	}
	return t.view(), nil
}
func (s *Service) AddWritingPart(ctx context.Context, uid uint64, id string, rev uint64, part int, blocks []dto.WritingBlock) (dto.WritingTask, error) {
	var empty dto.WritingTask
	t, err := s.lockWriting(ctx, uid, id)
	if err != nil {
		return empty, err
	}
	defer t.mu.Unlock()
	f, w := &t.flow, &t.work
	if f.state != "uploading" || f.revision != rev || part != len(w.original)+1 || part > f.parts {
		return empty, aiConflict
	}
	if err := validateWritingBlocks(w.original, blocks); err != nil {
		return empty, err
	}
	next := *w
	next.original = append(slices.Clone(w.original), blocks)
	if seo.Sensitive(next.article()) {
		return empty, aiBlocked
	}
	*w = next
	f.revision++
	f.part = part
	if part == f.parts {
		f.part, f.state = 1, "ready"
	}
	return t.view(), nil
}
func (s *Service) CancelWriting(ctx context.Context, uid uint64, id string, rev uint64) (dto.WritingTask, error) {
	t, err := s.lockWriting(ctx, uid, id)
	if err != nil {
		return dto.WritingTask{}, err
	}
	defer t.mu.Unlock()
	f := &t.flow
	// 在途请求的客户端只见过领取步骤前的版本。
	if f.state == "running" && rev == f.revision-1 {
		rev = f.revision
	}
	if err = f.cancel(rev); err != nil {
		return dto.WritingTask{}, err
	}
	if t.stop != nil {
		t.stop()
	}
	t.adoption = nil
	t.reason = "后续处理已停止，已发出的调用可能计费。"
	return t.view(), nil
}

func (s *Service) StepWriting(ctx context.Context, uid uint64, id string, rev uint64, action string, extra int) (dto.WritingTask, error) {
	var empty dto.WritingTask
	if (action != "continue" && action != "retry") || extra < 0 || extra > 6 || extra > 0 && action != "retry" {
		return empty, aiBadRequest
	}
	t, err := s.lockWriting(ctx, uid, id)
	if err != nil {
		return empty, err
	}
	f := t.flow
	if extra > 0 {
		if f.budget+extra > 128 {
			t.mu.Unlock()
			return empty, aiBadRequest
		}
		if err := f.extend(rev, extra); err != nil {
			t.mu.Unlock()
			return empty, err
		}
		rev = f.revision
	}
	step, err := f.begin(rev, action == "retry", time.Now())
	if err != nil || t.saved {
		t.mu.Unlock()
		if err == nil {
			err = aiConflict
		}
		return empty, err
	}
	w := t.work
	run, err := s.writingRun(ctx, uid, &w, step.stage)
	if err != nil {
		t.mu.Unlock()
		return empty, err
	}
	req, cancel := context.WithCancel(ctx)
	defer cancel()
	t.flow, t.stop, t.reason, t.adoption = f, cancel, "", nil
	t.mu.Unlock()
	// 工作副本只在这一轮调用完成、重新校验证据和权限后才提交。
	daily := false
	run.dailyLimit = func() { daily = true }
	run.reserved = func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.flow.charge(step) != nil {
			t.flow.calls++
		}
	}
	outcome, callErr := s.writeOnce(req, &w, step, run)
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.flow.current(step) {
		return empty, aiConflict
	}
	t.stop = nil
	f = t.flow
	if !f.charged {
		if errors.Is(callErr, aiRateLimited) && !daily {
			until := s.AI.writingRetryAt(uid)
			if err := f.deferStep(step, until); err != nil {
				return empty, err
			}
			t.reason = "账号调用频率已达上限，将在下一可用时段继续。"
		} else {
			f.revision++
			f.state = "failed"
			f.resumeAt = time.Time{}
			t.reason = "本次未发起模型请求，请检查配置或材料。"
			if daily {
				t.reason = "今日额度已用完，任务已暂停。"
			}
		}
	} else {
		if callErr != nil {
			outcome = writingFailed
			t.reason = "本阶段未取得有效结果。已保留前序成果，请确认后再试。"
		}
		if err := f.finish(step, outcome); err != nil {
			return empty, err
		}
	}
	if f.state == "ready" && f.calls >= f.budget {
		f.state = "failed"
		t.reason = "已达本次预算，追加预算后才能继续。"
	}
	if f.state == "needs_review" {
		t.reason = "尚有未覆盖或缺少依据的内容，已停止自动采用。"
	}
	if callErr != nil {
		w = t.work
	}
	if _, err := s.writingRun(ctx, uid, &w, f.stage); err != nil || time.Now().After(t.expires) {
		t.flow.state = "failed"
		t.flow.revision++
		if err == nil {
			err = aiConflict
		}
		return empty, err
	}
	// 仅在最终复核仍缺证、且账号和任务状态重新通过校验后记一次。
	if callErr == nil && f.state == "needs_review" && step.part == w.in.PartCount && (step.stage == "review" || step.stage == "recheck") {
		w.queuePolicyResearch(s.repo.Policies.ForRequest(ctx))
	}
	t.flow, t.work = f, w
	t.touch()
	return t.view(), nil
}
func (s *AIService) writingRetryAt(uid uint64) time.Time {
	s.limits.mu.Lock()
	defer s.limits.mu.Unlock()
	if w := s.limits.windows[aiLimitKey{user: uid}]; w != nil && len(w.starts) > 0 {
		return w.starts[0].Add(time.Minute + 250*time.Millisecond)
	}
	return time.Now().Add(time.Minute)
}
