//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证政策纠错技能测试在当前 HTTP 请求内逐步返回，客户端断开即停止
//
//  Date: 2026-12-30
//  Author: mixlinker

package handler

import (
	"bufio"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/correction"
)

// TestSkillStreamDisconnect 使用真实网络连接确认首帧立即送达、关闭响应后请求取消。
func TestSkillStreamDisconnect(t *testing.T) {
	stopped := make(chan struct{})
	router := gin.New()
	router.POST("/test", func(c *gin.Context) {
		streamSkillTest(c, func(ctx context.Context, send func(correction.TrialDetail) error) error {
			defer close(stopped)
			if err := send(correction.TrialDetail{
				Lines: []string{"标题", "原文"},
			}); err != nil {
				return err
			}
			// 模拟正在等待上游，必须在执行结束前就能读取首帧。
			<-ctx.Done()
			return ctx.Err()
		})
	})
	server := httptest.NewServer(router)
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	resp, err := client.Post(server.URL+"/test", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Content-Type") != "text/event-stream" || resp.Header.Get("Cache-Control") != "no-store" || resp.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatal("事件流没有禁止缓存或代理缓冲", resp.Header)
	}
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "data: ") || !strings.Contains(line, "原文") {
		t.Fatal("未收到首帧", line, err)
	}
	if err = resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("连接关闭后测试仍在执行")
	}
}

// TestSkillStreamErrors 开始前的版本冲突返回普通错误，开始后的业务和内部故障只输出安全信息。
func TestSkillStreamErrors(t *testing.T) {
	for _, streamed := range []bool{false, true} {
		for _, cause := range []error{ai.ErrConflict, errors.New("机密原文")} {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("POST", "/test", nil)
			streamSkillTest(c, func(ctx context.Context, send func(correction.TrialDetail) error) error {
				if streamed {
					if err := send(correction.TrialDetail{}); err != nil {
						return err
					}
				}
				return cause
			})
			want := http.StatusInternalServerError
			if cause == ai.ErrConflict {
				want = http.StatusConflict
			}
			if streamed {
				want = http.StatusOK
			}
			body := w.Body.String()
			if w.Code != want || strings.Contains(body, "机密原文") || !strings.Contains(body, "\"message\"") ||
				strings.HasPrefix(body, "data: ") != streamed {
				t.Fatal("技能测试错误响应异常", w.Code, body)
			}
		}
	}
}
