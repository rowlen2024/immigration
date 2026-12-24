package handler

import (
	"slices"
	"strconv"

	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/dto"
)

func (h *Handler) WritingRevision(c *gin.Context) {
	id, err := parseIDParam(c, "id")
	if err != nil || id == 0 {
		invalidAIRequest(c)
		return
	}
	out, err := h.svc.Writing.WritingPageRevision(c.Request.Context(), c.GetUint64("user_id"), id)
	aiReply(c, out, err)
}

// StartOriginalReview 准备数据库底稿，模型调用仍由用户确认后分步发起。
func (h *Handler) StartOriginalReview(c *gin.Context) {
	id, err := parseIDParam(c, "id")
	if err != nil || id == 0 {
		invalidAIRequest(c)
		return
	}
	var in dto.OriginalReviewInput
	if !aiRead(c, &in, "client_request_id", "base_revision") {
		return
	}
	if len(in.ProjectIDs) > 0 && !slices.Contains(c.GetStringSlice("permissions"), "projects:read") {
		c.AbortWithStatusJSON(403, dto.Error(403, "当前账号未获此项授权"))
		return
	}
	out, err := h.svc.Writing.StartOriginalReview(c.Request.Context(), c.GetUint64("user_id"), id, in)
	aiReply(c, out, err)
}

// RecordOriginalReview 只登记通过复核的原文及其政策依据。
func (h *Handler) RecordOriginalReview(c *gin.Context) {
	var in writingVersion
	rev := in.read(c, &in)
	if rev == 0 {
		return
	}
	err := h.svc.Writing.RecordOriginalReview(c.Request.Context(), c.GetUint64("user_id"), c.Param("id"), rev)
	aiReply(c, gin.H{"recorded": true}, err)
}

func (h *Handler) StartWriting(c *gin.Context) {
	var in dto.WritingInput
	if !aiRead(c, &in, "client_request_id", "mode", "subject", "scene", "budget") {
		return
	}
	if (len(in.ProjectIDs) > 0 || in.CategoryID != 0) && !slices.Contains(c.GetStringSlice("permissions"), "projects:read") ||
		in.PageID != 0 && !slices.Contains(c.GetStringSlice("permissions"), "pages:read") ||
		in.Mode != "seo" && !slices.Contains(c.GetStringSlice("permissions"), "ai:body") {
		c.AbortWithStatusJSON(403, dto.Error(403, "当前账号未获此项授权"))
		return
	}
	out, err := h.svc.Writing.StartWriting(c.Request.Context(), c.GetUint64("user_id"), in)
	aiReply(c, out, err)
}
func (h *Handler) GetWriting(c *gin.Context) {
	out, err := h.svc.Writing.GetWriting(c.Request.Context(), c.GetUint64("user_id"), c.Param("id"))
	aiReply(c, out, err)
}

type writingVersion struct {
	Revision string `json:"revision"`
}

func (v *writingVersion) read(c *gin.Context, req any, keys ...string) uint64 {
	if !aiRead(c, req, append(keys, "revision")...) {
		return 0
	}
	n, err := strconv.ParseUint(v.Revision, 10, 64)
	if err != nil || n == 0 || strconv.FormatUint(n, 10) != v.Revision {
		invalidAIRequest(c)
		return 0
	}
	return n
}
func (h *Handler) AddWritingPart(c *gin.Context) {
	var in struct {
		writingVersion
		Part   int                `json:"part"`
		Blocks []dto.WritingBlock `json:"blocks"`
	}
	rev := in.read(c, &in, "part", "blocks")
	if rev == 0 {
		return
	}
	out, err := h.svc.Writing.AddWritingPart(c.Request.Context(), c.GetUint64("user_id"), c.Param("id"), rev, in.Part, in.Blocks)
	aiReply(c, out, err)
}
func (h *Handler) StepWriting(c *gin.Context) {
	var in struct {
		writingVersion
		Action string `json:"action"`
		Extra  int    `json:"extra_budget"`
	}
	rev := in.read(c, &in, "action")
	if rev == 0 {
		return
	}
	extendAIWriteDeadline(c)
	out, err := h.svc.Writing.StepWriting(c.Request.Context(), c.GetUint64("user_id"), c.Param("id"), rev, in.Action, in.Extra)
	aiReply(c, out, err)
}
func (h *Handler) CancelWriting(c *gin.Context) {
	var in writingVersion
	rev := in.read(c, &in)
	if rev == 0 {
		return
	}
	out, err := h.svc.Writing.CancelWriting(c.Request.Context(), c.GetUint64("user_id"), c.Param("id"), rev)
	aiReply(c, out, err)
}
func (h *Handler) VerifyWriting(c *gin.Context) {
	var in struct {
		writingVersion
		Fields []string `json:"fields"`
	}
	rev := in.read(c, &in, "fields")
	if rev == 0 {
		return
	}
	out, err := h.svc.Writing.VerifyWriting(c.Request.Context(), c.GetUint64("user_id"), c.Param("id"), rev, in.Fields)
	aiReply(c, out, err)
}
