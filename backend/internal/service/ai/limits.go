//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  统一管理试连、编辑器与自动核验的进程内额度
//
//  Date: 2026-12-22
//  Author: mixlinker

package ai

import (
	"sync"
	"time"
)

// window 保存一分钟内的调用时间和仍在执行的请求数。
type window struct {
	// starts 按请求进入时间升序排列。
	starts []time.Time
	// busy 仅统计尚未释放的并发名额。
	busy int
}

// limitKey 将试连与实际生成的额度分开统计。
type limitKey struct {
	// user 为发起操作的账号编号，自动监测使用系统账号 0。
	user uint64
	// connectionTest 标记独立的试连额度。
	connectionTest bool
}

// Limits 对每个账号分别限制并发数和滚动分钟内的调用次数。
type Limits struct {
	// mu 保护所有窗口和释放回调。
	mu sync.Mutex
	// windows 仅保留活跃窗口。
	windows map[limitKey]*window
}

// Acquire 为 SEO、技能试跑、政策纠错、政策提取和自动监测预留并发与分钟名额。
func (l *Limits) Acquire(uid uint64, concurrent, perMinute int) (func(), error) {
	return l.acquire(limitKey{user: uid}, concurrent, perMinute)
}

// AcquireTest 使用每人一个并发、每分钟三次的独立试连限额。
func (l *Limits) AcquireTest(uid uint64) (func(), error) {
	return l.acquire(limitKey{
		user:           uid,
		connectionTest: true,
	}, 1, 3)
}

// acquire 返回仅释放并发名额的回调，已发起的请求继续占用分钟额度。
func (l *Limits) acquire(key limitKey, concurrent, perMinute int) (func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.windows == nil {
		l.windows = make(map[limitKey]*window)
	}
	now := time.Now()
	cutoff := now.Add(-time.Minute)
	for k, w := range l.windows {
		for len(w.starts) > 0 && w.starts[0].Before(cutoff) {
			w.starts = w.starts[1:]
		}
		if len(w.starts) == 0 && w.busy == 0 {
			delete(l.windows, k)
		}
	}
	w := l.windows[key]
	if w == nil {
		w = &window{}
		l.windows[key] = w
	}
	if w.busy >= concurrent || len(w.starts) >= perMinute {
		return nil, ErrRateLimited
	}
	w.starts = append(w.starts, now)
	w.busy++
	return func() { l.mu.Lock(); w.busy--; l.mu.Unlock() }, nil
}

// RetryAt 给编辑器留出窗口滚动和客户端计时误差。
func (l *Limits) RetryAt(uid uint64) time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	if w := l.windows[limitKey{user: uid}]; w != nil && len(w.starts) > 0 {
		return w.starts[0].Add(time.Minute + 250*time.Millisecond)
	}
	return time.Now().Add(time.Minute)
}

// SystemSlot 返回自动核验能再次发起请求的最早时间，零值表示无需等待。
func (l *Limits) SystemSlot(perMinute int) time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	if w := l.windows[limitKey{}]; w != nil && len(w.starts) >= perMinute {
		return w.starts[len(w.starts)-perMinute].Add(time.Minute)
	}
	return time.Time{}
}
