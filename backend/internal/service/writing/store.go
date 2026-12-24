//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  保存有界写作会话和可取消的在途步骤
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/service/ai"
)

// Store 在单进程内保存写作会话，正文材料由调用方的工作副本类型承载。
type Store[W any] struct {
	// mu 只保护任务索引，执行模型调用时不持有。
	mu sync.Mutex
	// tasks 以服务端生成的任务编号为键。
	tasks map[string]*Task[W]
}

// Task 分离任务身份、状态机、可变稿件和单次采用凭证。
type Task[W any] struct {
	// Mutex 串行保护该任务的状态，身份字段在插入后不再变化。
	sync.Mutex
	// ID 为服务端任务编号。
	ID string
	// client 为账号内的幂等请求编号。
	client string
	// owner 是任务创建账号。
	owner uint64
	// digest 绑定首次提交的创作材料。
	digest [32]byte
	// created 限定任务总寿命。
	created time.Time
	// Expires 为下一次失效时间。
	Expires time.Time
	// Flow 管理批次、预算与步骤版本。
	Flow Flow
	// Work 保存当前通过复核的工作副本。
	Work W
	// Stop 取消已领取步骤的在途请求。
	Stop context.CancelFunc
	// Reason 说明当前任务的等待或失败原因。
	Reason string
	// Adoption 保存最近签发的采用凭证。
	Adoption *dto.WritingAdoption
	// VerifiedUntil 是本次采用凭证的有效期限。
	VerifiedUntil time.Time
	// Saved 标记已完成保存事务的任务。
	Saved bool
}

// Touch 将空闲截止时间延长到半小时后，最长保留两小时。
func (t *Task[W]) Touch() {
	t.Expires = time.Now().Add(30 * time.Minute)
	if end := t.created.Add(2 * time.Hour); end.Before(t.Expires) {
		t.Expires = end
	}
}

// sweep 每分钟清理过期任务，不阻塞正在提交的请求。
func (store *Store[W]) sweep() {
	store.mu.Lock()
	defer store.mu.Unlock()
	for id, t := range store.tasks {
		if t.TryLock() {
			if !time.Now().Before(t.Expires) {
				delete(store.tasks, id)
			}
			t.Unlock()
		}
	}
	if len(store.tasks) > 0 {
		time.AfterFunc(time.Minute, store.sweep)
	} else {
		store.tasks = nil
	}
}

// discard 释放未发起调用的原文预览。保留空索引到下一轮清理，避免重复启动定时器。
func (store *Store[W]) discard(id string) {
	store.mu.Lock()
	defer store.mu.Unlock()
	delete(store.tasks, id)
}

// existing 在读取有时效的上轮材料前识别创建重试。并发创建仍由 Insert 最终去重。
func (store *Store[W]) existing(owner uint64, client string, digest [32]byte) (string, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	for _, item := range store.tasks {
		if item.owner == owner && item.client == client {
			if item.digest != digest {
				return "", ai.ErrConflict
			}
			return item.ID, nil
		}
	}
	return "", nil
}

// Insert 在同一把索引锁内去重并检查容量，重试不再占用新名额。
func (store *Store[W]) Insert(owner uint64, client string, digest [32]byte, work W, flow Flow) (*Task[W], bool, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	count := 0
	for _, item := range store.tasks {
		if item.owner != owner {
			continue
		}
		if item.client == client {
			if digest != item.digest {
				return nil, false, ai.ErrConflict
			}
			return item, false, nil
		}
		count++
	}
	// 单个账号可容纳工作台一批二十篇和编辑器任务。
	if count >= 32 || len(store.tasks) >= 256 {
		return nil, false, ai.ErrRateLimited
	}
	if store.tasks == nil {
		store.tasks = make(map[string]*Task[W])
		time.AfterFunc(time.Minute, store.sweep)
	}
	task := &Task[W]{
		ID:      uuid.NewString(),
		owner:   owner,
		client:  client,
		digest:  digest,
		created: time.Now(),
		Work:    work,
		Flow:    flow,
	}
	task.Touch()
	store.tasks[task.ID] = task
	return task, true, nil
}

// Lock 获取本人尚未过期的任务。调用方在复查权限后续期，使用完毕后解锁。
func (store *Store[W]) Lock(uid uint64, id string) (*Task[W], error) {
	store.mu.Lock()
	task := store.tasks[id]
	store.mu.Unlock()
	if task == nil || uid == 0 || uid != task.owner {
		return nil, ai.ErrNotFound
	}
	task.Lock()
	if !time.Now().Before(task.Expires) {
		task.Unlock()
		return nil, ai.ErrNotFound
	}
	return task, nil
}
