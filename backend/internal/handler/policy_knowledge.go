package handler

import (
	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/dto"
)

func (h *Handler) PolicyKnowledge(c *gin.Context) {
	page, size, ok := policyPage(c)
	if !ok {
		return
	}
	data, err := h.svc.Policies.Knowledge(c.Request.Context(), c.Query("status"), page, size)
	aiReply(c, data, err)
}
func (h *Handler) ConfirmPolicySource(c *gin.Context) {
	id := policyNumber(c, "id")
	var in struct {
		Revision uint64 `json:"revision"`
	}
	if id == 0 || !aiRead(c, &in, "revision") {
		return
	}
	data, err := h.svc.Policies.ConfirmSource(c.Request.Context(), c.GetUint64("user_id"), id, in.Revision)
	aiReply(c, data, err)
}
func (h *Handler) VerifyPolicyKnowledge(c *gin.Context) {
	var in dto.PolicyVerifyInput
	if !aiRead(c, &in, "items", "reviewed") {
		return
	}
	err := h.svc.Policies.VerifyKnowledge(c.Request.Context(), c.GetUint64("user_id"), in)
	aiReply(c, gin.H{"verified": len(in.Items)}, err)
}
func (h *Handler) PolicySourceLinks(c *gin.Context) {
	page, size, ok := policyPage(c)
	if !ok {
		return
	}
	data, err := h.svc.Policies.Links(c.Request.Context(), page, size)
	aiReply(c, data, err)
}
func (h *Handler) DecidePolicyLink(c *gin.Context) {
	id := policyNumber(c, "id")
	var in struct {
		Action string `json:"action"`
		Title  string `json:"title"`
	}
	if id == 0 || !aiRead(c, &in, "action") {
		return
	}
	err := h.svc.Policies.DecideLink(c.Request.Context(), c.GetUint64("user_id"), id, in.Action, in.Title)
	aiReply(c, gin.H{"id": id}, err)
}
func (h *Handler) PolicyResearch(c *gin.Context) {
	page, size, ok := policyPage(c)
	if !ok {
		return
	}
	data, err := h.svc.Policies.Research(c.Request.Context(), page, size)
	aiReply(c, data, err)
}
func (h *Handler) ResolvePolicyResearch(c *gin.Context) {
	id := policyNumber(c, "id")
	var in struct {
		Occurrences int `json:"occurrences"`
	}
	if id == 0 || !aiRead(c, &in, "occurrences") {
		return
	}
	err := h.svc.Policies.ResolveResearch(c.Request.Context(), id, in.Occurrences)
	aiReply(c, gin.H{"id": id}, err)
}

func (h *Handler) MaintainPolicy(c *gin.Context) {
	id := policyNumber(c, "id")
	var in dto.PolicyMaintenanceInput
	if id == 0 || !aiRead(c, &in, "version", "revision", "paused") {
		return
	}
	err := h.svc.Policies.Maintenance(c.Request.Context(), c.GetUint64("user_id"), id, in)
	aiReply(c, gin.H{"id": id, "paused": in.Paused}, err)
}
