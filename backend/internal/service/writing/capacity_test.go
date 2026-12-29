//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  测量单进程 SEO 任务容量的内存分配
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"runtime"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/google/uuid"
)

// TestWritingStoreFootprint 记录完整正文 SEO 任务在不同任务数下的累计分配量，测量值不作跨平台断言。
func TestWritingStoreFootprint(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var store taskStore
		flow, err := NewFlow("seo", 1)
		if err != nil {
			t.Fatal(err)
		}
		var start, observed runtime.MemStats
		// 每项任务使用独立的四千字正文，计入材料和任务索引的内存分配。
		counts := []int{1, 32, 256}
		allocations := make([]uint64, len(counts))
		runtime.ReadMemStats(&start)
		n := 0
		for i, count := range counts {
			for ; n < count; n++ {
				task := storedSEOTask(uint64(n/32+1), uuid.NewString(), strings.Repeat("文", 4000), flow)
				if _, added, err := store.insert(task); err != nil || !added {
					t.Fatal(n, err)
				}
			}
			runtime.ReadMemStats(&observed)
			allocations[i] = observed.TotalAlloc - start.TotalAlloc
		}
		for i, count := range counts {
			t.Logf("%d 个任务累计分配 %d 字节", count, allocations[i])
		}
	})
}
