package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/repository"
)

func correctionID(c *gin.Context) uint64 {
	id, err := parseIDParam(c, "id")
	if err != nil || id == 0 || strconv.FormatUint(id, 10) != c.Param("id") {
		invalidAIRequest(c)
		return 0
	}
	return id
}
func (h *Handler) StartCorrection(c *gin.Context) {
	id := correctionID(c)
	if id == 0 {
		return
	}
	var in struct {
		Request  string  `json:"client_request_id"`
		Base     string  `json:"base_revision"`
		Expected *uint64 `json:"expected_task_id"`
	}
	if !aiRead(c, &in, "client_request_id") {
		return
	}
	var expected []uint64
	if in.Expected != nil {
		expected = []uint64{*in.Expected}
	}
	tasks, err := h.svc.Corrections.Start(c.Request.Context(), c.GetUint64("user_id"), []uint64{id}, in.Request, in.Base, expected)
	if err != nil {
		aiReply(c, nil, err)
		return
	}
	aiReply(c, tasks[0], nil)
}
func (h *Handler) BatchCorrections(c *gin.Context) {
	var in struct {
		Request  string   `json:"client_request_id"`
		Pages    []uint64 `json:"page_ids"`
		Expected []uint64 `json:"expected_task_ids"`
	}
	if !aiRead(c, &in, "client_request_id", "page_ids") {
		return
	}
	tasks, err := h.svc.Corrections.Start(c.Request.Context(), c.GetUint64("user_id"), in.Pages, in.Request, "", in.Expected)
	aiReply(c, gin.H{"items": tasks}, err)
}

func (h *Handler) CorrectionActive(c *gin.Context) {
	items, err := h.svc.Corrections.ActiveTasks(c.Request.Context(), c.GetUint64("user_id"))
	aiReply(c, gin.H{"items": items}, err)
}

func (h *Handler) CorrectionStatuses(c *gin.Context) {
	var in struct {
		Pages []uint64 `json:"page_ids"`
	}
	if !aiRead(c, &in, "page_ids") {
		return
	}
	out, err := h.svc.Corrections.List(c.Request.Context(), repository.CorrectionFilter{UserID: c.GetUint64("user_id"), IDs: in.Pages, Page: 1, Size: 100})
	aiReply(c, out, err)
}
func (h *Handler) CorrectionTasks(c *gin.Context) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil {
		invalidAIRequest(c)
		return
	}
	size, err := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	if err != nil {
		invalidAIRequest(c)
		return
	}
	var pid uint64
	if c.Param("id") != "" {
		pid = correctionID(c)
		if pid == 0 {
			return
		}
	} else if raw, ok := c.GetQuery("page_id"); ok {
		pid, err = strconv.ParseUint(raw, 10, 64)
		if err != nil || pid == 0 {
			invalidAIRequest(c)
			return
		}
	}
	out, err := h.svc.Corrections.List(c.Request.Context(), repository.CorrectionFilter{UserID: c.GetUint64("user_id"), PageID: pid, Status: c.Query("status"), Page: page, Size: size})
	aiReply(c, out, err)
}
func (h *Handler) CorrectionPage(c *gin.Context) {
	id := correctionID(c)
	if id == 0 {
		return
	}
	out, err := h.svc.Corrections.Page(c.Request.Context(), c.GetUint64("user_id"), id)
	aiReply(c, out, err)
}
func (h *Handler) CorrectionLatest(c *gin.Context) {
	id := correctionID(c)
	if id == 0 {
		return
	}
	out, err := h.svc.Corrections.Latest(c.Request.Context(), c.GetUint64("user_id"), id)
	aiReply(c, gin.H{"task": out}, err)
}
func (h *Handler) CorrectionDetail(c *gin.Context) {
	id := correctionID(c)
	if id == 0 {
		return
	}
	out, err := h.svc.Corrections.Detail(c.Request.Context(), c.GetUint64("user_id"), id)
	aiReply(c, out, err)
}
func (h *Handler) CorrectionCancel(c *gin.Context) {
	id := correctionID(c)
	if id == 0 {
		return
	}
	out, err := h.svc.Corrections.Cancel(c.Request.Context(), c.GetUint64("user_id"), id)
	aiReply(c, out, err)
}
func (h *Handler) CorrectionRetry(c *gin.Context) {
	id := correctionID(c)
	if id == 0 {
		return
	}
	out, err := h.svc.Corrections.Retry(c.Request.Context(), c.GetUint64("user_id"), id)
	aiReply(c, out, err)
}
func (h *Handler) CorrectionDecision(c *gin.Context) {
	id := correctionID(c)
	if id == 0 {
		return
	}
	var in struct {
		Decision string `json:"decision"`
	}
	if !aiRead(c, &in, "decision") {
		return
	}
	out, err := h.svc.Corrections.Decide(c.Request.Context(), c.GetUint64("user_id"), id, in.Decision)
	aiReply(c, out, err)
}

type correctionSelection struct {
	Base string   `json:"base_revision"`
	IDs  []uint64 `json:"finding_ids"`
}

func (h *Handler) CorrectionDraft(c *gin.Context) {
	id := correctionID(c)
	var in correctionSelection
	if id == 0 || !aiRead(c, &in, "base_revision", "finding_ids") {
		return
	}
	out, err := h.svc.Corrections.Draft(c.Request.Context(), c.GetUint64("user_id"), id, in.Base, in.IDs)
	aiReply(c, out, err)
}

func (h *Handler) CorrectionSave(c *gin.Context) {
	id := correctionID(c)
	var in correctionSelection
	if id == 0 || !aiRead(c, &in, "base_revision", "finding_ids") {
		return
	}
	out, err := h.svc.Corrections.Save(c.Request.Context(), c.GetUint64("user_id"), id, in.Base, in.IDs)
	aiReply(c, out, err)
}
