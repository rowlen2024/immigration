package handler

import (
	"slices"
	"strconv"

	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/service"
)

func policyNumber(c *gin.Context, key string) uint64 {
	n, err := strconv.ParseUint(c.Param(key), 10, 64)
	if err != nil || n == 0 {
		invalidAIRequest(c)
		return 0
	}
	return n
}

func policyPage(c *gin.Context) (int, int, bool) {
	page, e1 := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, e2 := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	if e1 != nil || e2 != nil || page < 1 || page > 2147483647 || size < 1 || size > 100 {
		return 0, 0, invalidAIRequest(c)
	}
	return page, size, true
}

func requirePolicyPermission(c *gin.Context, permissions ...string) bool {
	for _, code := range permissions {
		if !slices.Contains(c.GetStringSlice("permissions"), code) {
			c.AbortWithStatusJSON(403, dto.Error(403, "无权执行该政策操作"))
			return false
		}
	}
	return true
}

func (h *Handler) FactMatches(c *gin.Context) {
	var in service.FactRequest
	if !aiRead(c, &in, "page_type", "subject", "blocks", "partial") {
		return
	}
	if !in.ReviewOptions.Valid() {
		invalidAIRequest(c)
		return
	}
	data, err := h.svc.Policies.MatchFacts(c.Request.Context(), c.GetUint64("user_id"), in)
	aiReply(c, data, err)
}

func (h *Handler) PolicyMatches(c *gin.Context) {
	var in policy.MatchRequest
	if !aiRead(c, &in, "scene", "text") {
		return
	}
	switch in.Scene {
	case "seo-page", "seo-news":
		if !requirePolicyPermission(c, "pages:write") {
			return
		}
	case "body":
		if !requirePolicyPermission(c, "pages:write", "ai:body") {
			return
		}
	case "seo-category":
		if !requirePolicyPermission(c, "projects:write") {
			return
		}
	default:
		invalidAIRequest(c)
		return
	}
	data, err := h.svc.Policies.Match(c.Request.Context(), c.GetUint64("user_id"), in)
	aiReply(c, data, err)
}

func (h *Handler) Policies(c *gin.Context) {
	page, size, ok := policyPage(c)
	if !ok {
		return
	}
	data, err := h.svc.Policies.List(c.Request.Context(), dto.PolicyQuery{Page: page, PerPage: size,
		Jurisdiction: c.Query("jurisdiction"), Program: c.Query("program"), Topic: c.Query("topic"), State: c.Query("state"), Keyword: c.Query("keyword"), ReviewBy: c.Query("review_by")})
	aiReply(c, data, err)
}

func (h *Handler) CreatePolicy(c *gin.Context) {
	var in dto.PolicyCreate
	if !aiRead(c, &in, "policy_key", "draft") {
		return
	}
	data, err := h.svc.Policies.Create(c.Request.Context(), c.GetUint64("user_id"), in)
	aiReply(c, data, err)
}

func (h *Handler) Policy(c *gin.Context) {
	id := policyNumber(c, "id")
	if id == 0 {
		return
	}
	data, err := h.svc.Policies.Detail(c.Request.Context(), id)
	aiReply(c, data, err)
}

func (h *Handler) EditPolicy(route string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := policyNumber(c, "id")
		if id == 0 {
			return
		}
		var in dto.PolicyEdit
		if !aiRead(c, &in, "base_version", "draft_revision") {
			return
		}
		op := route
		switch route {
		case "draft":
			if in.Action != "save" && in.Action != "discard" {
				invalidAIRequest(c)
				return
			}
			op = in.Action
		case "review":
			if in.Action != "submit" && in.Action != "return" {
				invalidAIRequest(c)
				return
			}
			if in.Action == "return" && !requirePolicyPermission(c, "ai:policy-publish") {
				return
			}
			op = in.Action
		default:
			if in.Action != "" {
				invalidAIRequest(c)
				return
			}
		}
		data, err := h.svc.Policies.Edit(c.Request.Context(), c.GetUint64("user_id"), id, op, in)
		aiReply(c, data, err)
	}
}
func (h *Handler) PolicyHistory(c *gin.Context) {
	id := policyNumber(c, "id")
	if id == 0 {
		return
	}
	page, size, ok := policyPage(c)
	if !ok {
		return
	}
	data, err := h.svc.Policies.History(c.Request.Context(), id, page, size)
	aiReply(c, data, err)
}
func (h *Handler) PolicyVersion(c *gin.Context) {
	id := policyNumber(c, "id")
	if id == 0 {
		return
	}
	version := policyNumber(c, "version")
	if version == 0 {
		return
	}
	data, err := h.svc.Policies.Version(c.Request.Context(), id, version)
	aiReply(c, data, err)
}
