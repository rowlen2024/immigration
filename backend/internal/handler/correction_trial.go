//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  技能管理中的政策纠错选稿和即时测试接口
//
//  Date: 2026-12-30
//  Author: mixlinker

package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/correction"
)

// TrialArticles 按标题或精确编号请求一页可核查的文章摘要。
func (h *Handler) TrialArticles(c *gin.Context) {
	page, e1 := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, e2 := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	if e1 != nil || e2 != nil || page < 1 || page > 1000000 || size < 1 || size > 100 {
		invalidAIRequest(c)
		return
	}
	title := c.Query("title")
	var id uint64
	if raw, ok := c.GetQuery("id"); ok {
		var err error
		id, err = strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 || title != "" {
			invalidAIRequest(c)
			return
		}
	}
	rows, total, err := h.svc.Corrections.TrialArticles(c.Request.Context(), c.GetUint64("user_id"), id, title, page, size)
	if err != nil {
		aiReply(c, nil, err)
		return
	}
	c.JSON(200, dto.SuccessPaginated(rows, page, size, total))
}

// TrialRevision 返回选中当前稿的完整页面版本，不回传正文。
func (h *Handler) TrialRevision(c *gin.Context) {
	if id := correctionID(c); id != 0 {
		rev, err := h.svc.Corrections.TrialRevision(c.Request.Context(), c.GetUint64("user_id"), id)
		aiReply(c, gin.H{
			"base_revision": rev,
		}, err)
	}
}

// TestPolicySkill 在原请求中返回测试进度，关闭连接即终止执行。
func (h *Handler) TestPolicySkill(c *gin.Context) {
	var req correction.TrialRequest
	if !aiRead(c, &req, "client_request_id", "active_version", "draft_revision", "mode") {
		return
	}
	uid := c.GetUint64("user_id")
	streamSkillTest(c, func(ctx context.Context, send func(correction.TrialDetail) error) error {
		return h.svc.Corrections.TestSkill(ctx, uid, req, send)
	})
}

// streamSkillTest 仅由请求协程写响应。首帧前沿用后台错误码，首帧后发送安全的错误提示。
func streamSkillTest(c *gin.Context, run func(context.Context, func(correction.TrialDetail) error) error) {
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	frames := make(chan []byte)
	done := make(chan error, 1)
	go func() {
		// 请求协程的异常恢复中间件不覆盖执行协程。
		defer func() {
			if recover() != nil {
				done <- errors.New("技能测试执行异常")
			}
		}()
		done <- run(ctx, func(update correction.TrialDetail) error {
			// 在下一步更新进度之前完成编码，不在协程之间共享可变结果。
			payload, err := json.Marshal(update)
			if err != nil {
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case frames <- payload:
				return nil
			}
		})
	}()

	// 单篇可能需要多轮联网。每次写入刷新时限，心跳仅维持当前连接，不触发模型请求。
	heartbeat := time.NewTicker(10 * time.Second)
	defer heartbeat.Stop()
	writer := http.NewResponseController(c.Writer)
	for {
		var payload []byte
		var finish bool
		select {
		case <-ctx.Done():
			return
		case err := <-done:
			if err == nil || ctx.Err() != nil {
				return
			}
			if !c.Writer.Written() {
				aiReply(c, nil, err)
				return
			}
			code, msg := 500, "技能测试中断，请重新测试。"
			var issue *ai.Error
			if errors.As(err, &issue) {
				code, msg = issue.Code, issue.Message
			}
			payload, _ = json.Marshal(dto.Error(code, msg))
			finish = true
		case payload = <-frames:
			if !c.Writer.Written() {
				c.Header("Content-Type", "text/event-stream")
				c.Header("X-Accel-Buffering", "no")
				c.Header("Cache-Control", "no-store")
			}
		case <-heartbeat.C:
			if !c.Writer.Written() {
				continue
			}
		}
		extendAIWriteDeadline(c)
		var err error
		if payload == nil {
			_, err = c.Writer.WriteString(": heartbeat\n\n")
		} else {
			_, err = fmt.Fprintf(c.Writer, "data: %s\n\n", payload)
		}
		if err != nil || writer.Flush() != nil || finish {
			return
		}
	}
}
