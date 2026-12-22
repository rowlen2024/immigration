//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  测量写作单进程任务容量的内存分配
//
//  Date: 2026-12-22
//  Author: mixlinker

package service

import (
	"runtime"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/service/writing"
)

// TestWritingStoreFootprint 记录单批优化稿在不同任务数下的累计分配量，测量值不作跨平台断言。
func TestWritingStoreFootprint(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var store writing.Store[writingWork]
		flow, err := writing.NewFlow("optimize", 1, 4)
		if err != nil {
			t.Fatal(err)
		}
		var start, snapshot runtime.MemStats
		// 使用独立的四千字正文，计入任务创建时的输入摘要和序列化分配。
		counts := []int{1, 32, 256}
		allocations := make([]uint64, len(counts))
		runtime.ReadMemStats(&start)
		n := 0
		for i, count := range counts {
			for ; n < count; n++ {
				in := dto.WritingInput{
					ClientRequestID: uuid.NewString(),
					Mode:            "optimize",
					Scene:           "seo-page",
					PartCount:       1,
					Budget:          4,
					Blocks: []dto.WritingBlock{{
						ID:   "B1",
						Kind: "paragraph",
						Text: strings.Repeat("稿", 4000),
					}},
				}
				w := writingWork{
					in:        in,
					original:  [][]dto.WritingBlock{in.Blocks},
					candidate: make([][]dto.WritingBlock, 1),
				}
				if _, added, err := store.Insert(uint64(n/32+1), in.ClientRequestID, factDigest(in), w, flow); err != nil || !added {
					t.Fatal(n, err)
				}
			}
			runtime.ReadMemStats(&snapshot)
			allocations[i] = snapshot.TotalAlloc - start.TotalAlloc
		}
		for i, count := range counts {
			t.Logf("%d 个任务累计分配 %d 字节", count, allocations[i])
		}
	})
}
