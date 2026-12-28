package handler

import (
	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/dto"
)

func (h *Handler) PolicyDiagnosis(c *gin.Context) {
	id := policyNumber(c, "id")
	if id == 0 {
		return
	}
	out, err := h.svc.Policies.Diagnosis(c.Request.Context(), id)
	aiReply(c, out, err)
}

func (h *Handler) RetryPolicy(c *gin.Context) {
	id := policyNumber(c, "id")
	var in dto.PolicyRetry
	if id == 0 || !aiRead(c, &in, "version", "revision") {
		return
	}
	err := h.svc.Policies.RetryPolicy(c.Request.Context(), c.GetUint64("user_id"), id, in)
	aiReply(c, gin.H{"id": id, "queued": true}, err)
}

func (h *Handler) ConfirmPolicy(c *gin.Context) {
	id := policyNumber(c, "id")
	var in dto.PolicyConfirmation
	if id == 0 || !aiRead(c, &in, "version", "revision", "token", "reviewed", "reason") {
		return
	}
	err := h.svc.Policies.ConfirmPolicy(c.Request.Context(), c.GetUint64("user_id"), id, in)
	aiReply(c, gin.H{"id": id, "confirmed": true}, err)
}

func (h *Handler) ReanalyzePolicySource(c *gin.Context) {
	id := policyNumber(c, "id")
	var in struct {
		Revision uint64 `json:"revision"`
	}
	if id == 0 || !aiRead(c, &in, "revision") {
		return
	}
	err := h.svc.Policies.ReanalyzeSource(c.Request.Context(), c.GetUint64("user_id"), id, in.Revision)
	aiReply(c, gin.H{"id": id, "queued": true}, err)
}
