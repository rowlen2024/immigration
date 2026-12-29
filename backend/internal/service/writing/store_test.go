//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证 SEO 任务隔离、容量、幂等和失效
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/service/ai"
)

// storedSEOTask 为索引测试构造待保存的 SEO 任务。
func storedSEOTask(owner uint64, client, body string, flow Flow) *seoTask {
	return &seoTask{
		owner: owner,
		in: dto.WritingInput{
			ClientRequestID: client,
			Mode:            "seo",
			Scene:           "seo-page",
			Budget:          flow.Budget,
			SEO: dto.WritingSEO{
				Body: body,
			},
		},
		Flow: flow,
	}
}

// TestStoreCapacity 验证同账号幂等、多账号隔离、两层容量和重启后的行为。
func TestStoreCapacity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var store taskStore
		flow, err := NewFlow("seo", 1)
		if err != nil {
			t.Fatal(err)
		}
		first, created, err := store.insert(storedSEOTask(1, "0", "原文", flow))
		if err != nil || !created {
			t.Fatal(err)
		}
		for uid := uint64(1); uid <= 8; uid++ {
			for j := 0; j < 32; j++ {
				item, added, e := store.insert(storedSEOTask(uid, strconv.Itoa(j), "原文", flow))
				duplicate := uid == 1 && j == 0
				if e != nil || added == duplicate || (item == first) != duplicate {
					t.Fatalf("任务去重失败 %d/%d %v", uid, j, e)
				}
			}
			if _, _, err := store.insert(storedSEOTask(uid, "32", "原文", flow)); err != ai.ErrRateLimited {
				t.Fatal("账号超额", err)
			}
		}
		if _, _, err := store.insert(storedSEOTask(9, "0", "原文", flow)); err != ai.ErrRateLimited {
			t.Fatal("进程超额", err)
		}
		if _, _, err := store.insert(storedSEOTask(1, "0", "变更后的正文", flow)); err != ai.ErrConflict {
			t.Fatal("覆盖同号材料", err)
		}
		if _, err := store.Lock(2, first.ID); err != ai.ErrNotFound {
			t.Fatal("跨账号读取", err)
		}
		var restarted taskStore
		if _, err := restarted.Lock(1, first.ID); err != ai.ErrNotFound {
			t.Fatal("跨实例读取", err)
		}
		// 每二十分钟访问一次，验证其它任务清理和总寿命上限。
		for i := 1; i <= 5; i++ {
			time.Sleep(20 * time.Minute)
			task, err := store.Lock(1, first.ID)
			if err != nil {
				t.Fatal(err)
			}
			task.Touch()
			task.Unlock()
			if i == 2 {
				if _, _, e := store.insert(storedSEOTask(9, "0", "原文", flow)); e != nil {
					t.Fatal("空闲过期未释放", e)
				}
			}
		}
		time.Sleep(20 * time.Minute)
		if _, err := store.Lock(1, first.ID); err != ai.ErrNotFound {
			t.Fatal("超过总寿命", err)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if len(store.tasks) != 0 {
			t.Fatal("过期任务未清理")
		}
	})
}

// TestStoreConcurrentRetry 确认同时提交的相同材料只建立一份任务。
func TestStoreConcurrentRetry(t *testing.T) {
	var store taskStore
	var group sync.WaitGroup
	flow, err := NewFlow("seo", 1)
	if err != nil {
		t.Fatal(err)
	}
	for range 32 {
		group.Go(func() {
			if _, _, err := store.insert(storedSEOTask(1, "同一提交", "原文", flow)); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.tasks) != 1 {
		t.Fatal("重复创建任务", len(store.tasks))
	}
}
