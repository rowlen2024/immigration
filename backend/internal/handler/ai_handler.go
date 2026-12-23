package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"mygo-immigration/backend/internal/dto"

	"mygo-immigration/backend/internal/service/ai"
	pagesvc "mygo-immigration/backend/internal/service/page"
)

// An individual allow override must not reactivate a suspended user or role.
func (h *Handler) RequireActiveAIUser(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	uid := c.GetUint64("user_id")
	if uid == 0 || !h.svc.AI.ActiveUser(c.Request.Context(), uid) {
		c.AbortWithStatusJSON(403, dto.Error(403, "账号或角色不可用"))
		return
	}
	c.Next()
}

func aiReply(c *gin.Context, data any, err error) {
	if err == nil {
		c.JSON(http.StatusOK, dto.Success(data))
		return
	}
	if errors.Is(err, pagesvc.ErrPageInput) {
		pageWriteReply(c, nil, err)
		return
	}
	var safe *ai.Error
	if errors.As(err, &safe) {
		c.JSON(safe.Code, dto.Error(safe.Code, safe.Message))
		return
	}
	// Never include driver, request, model or upstream text in the response or log.
	slog.Error("AI 操作失败", "route", c.FullPath(), "user", c.GetUint64("user_id"))
	c.JSON(500, dto.Error(500, "处理请求失败，请稍后重试"))
}

func invalidAIRequest(c *gin.Context) bool {
	c.JSON(400, dto.Error(400, "请检查输入字段、版本和格式"))
	return false
}

var aiField = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// encoding/json accepts case-insensitive matches and last-key-wins. Inspect
// both the request and the nested rules, dependencies and sample objects.
func aiKeys(body []byte, depth int) map[string]bool {
	if depth > 6 {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(body))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil
	}
	keys := map[string]bool{}
	for d.More() {
		t, err := d.Token()
		key, ok := t.(string)
		var value json.RawMessage
		if err != nil || !ok || !aiField.MatchString(key) || keys[key] ||
			d.Decode(&value) != nil || bytes.Equal(value, []byte("null")) {
			return nil
		}
		if !aiValueOK(value, depth+1) {
			return nil
		}
		keys[key] = true
	}
	if _, err := d.Token(); err != nil {
		return nil
	}
	return keys
}

// Arrays of proof sources and editor blocks need the same duplicate-key
// and null checks as top-level request objects.
func aiValueOK(raw json.RawMessage, depth int) bool {
	if depth > 6 || len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return false
	}
	switch raw[0] {
	case '{':
		return aiKeys(raw, depth) != nil
	case '[':
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return false
		}
		for _, it := range items {
			if !aiValueOK(it, depth+1) {
				return false
			}
		}
	}
	return true
}

// Reject ambiguous JSON (duplicate keys, null fields and trailing values) as
// well as unrecognised fields. For versioned operations zero is a valid value.
func aiRead(c *gin.Context, out any, required ...string) bool {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	if err != nil || !utf8.Valid(body) {
		return invalidAIRequest(c)
	}
	keys := aiKeys(body, 0)
	if keys == nil {
		return invalidAIRequest(c)
	}
	for _, key := range required {
		if !keys[key] {
			return invalidAIRequest(c)
		}
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(out) != nil || dec.Decode(new(any)) != io.EOF {
		return invalidAIRequest(c)
	}
	if change, ok := out.(*dto.AISettingsChange); ok && change.Action != "apply" && len(keys) != 2 {
		return invalidAIRequest(c)
	}
	return true
}

// Only model calls need longer than the server's normal 15s write deadline.
// Leave time for validation, result processing and writing a 504 on timeout.
func extendAIWriteDeadline(c *gin.Context) {
	const budget = (ai.MaxTimeoutSeconds + 5) * time.Second
	if err := http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(budget)); err != nil {
		slog.Warn("无法延长模型请求写入时限", "route", c.FullPath(), "error", err)
	}
}

func (h *Handler) AISettings(c *gin.Context) {
	data, err := h.svc.AI.Settings(c.Request.Context())
	aiReply(c, data, err)
}

func (h *Handler) TestAISettings(c *gin.Context) {
	var req dto.AIConnection
	if !aiRead(c, &req, "version") {
		return
	}
	extendAIWriteDeadline(c)
	data, err := h.svc.AI.TestSettings(c.Request.Context(), c.GetUint64("user_id"), req)
	aiReply(c, data, err)
}

func (h *Handler) ChangeAISettings(c *gin.Context) {
	var req dto.AISettingsChange
	if !aiRead(c, &req, "version", "action") {
		return
	}
	data, err := h.svc.AI.ChangeSettings(c.Request.Context(), c.GetUint64("user_id"), req)
	aiReply(c, data, err)
}

func (h *Handler) AIWritingSkills(c *gin.Context) {
	data, err := h.svc.AI.ListWritingSkills(c.Request.Context())
	aiReply(c, data, err)
}

func (h *Handler) AISkill(c *gin.Context) {
	data, err := h.svc.AI.Skill(c.Request.Context(), c.Param("key"))
	aiReply(c, data, err)
}

func (h *Handler) AIDraft(c *gin.Context) {
	var req dto.AIDraftRequest
	if !aiRead(c, &req, "active_version", "draft_revision", "action") {
		return
	}
	data, err := h.svc.AI.ChangeDraft(c.Request.Context(), c.GetUint64("user_id"), c.Param("key"), req)
	aiReply(c, data, err)
}

func aiReadVersioned(c *gin.Context, out any) bool {
	return aiRead(c, out, "active_version", "draft_revision", "dependencies", "model_settings_version", "suite_version")
}

func (h *Handler) AIWritingTrial(c *gin.Context) {
	var req dto.AIWritingTrial
	if !aiReadVersioned(c, &req) {
		return
	}
	extendAIWriteDeadline(c)
	data, err := h.svc.AI.WritingTrial(c.Request.Context(), c.GetUint64("user_id"), c.Param("key"), req)
	aiReply(c, data, err)
}

func (h *Handler) AIPublish(c *gin.Context) {
	var req dto.AISkillPublish
	if !aiReadVersioned(c, &req) {
		return
	}
	data, err := h.svc.AI.Publish(c.Request.Context(), c.GetUint64("user_id"), c.Param("key"), req)
	aiReply(c, data, err)
}

func (h *Handler) AIRollback(c *gin.Context) {
	var req dto.AISkillRollback
	if !aiReadVersioned(c, &req) {
		return
	}
	data, err := h.svc.AI.Rollback(c.Request.Context(), c.GetUint64("user_id"), c.Param("key"), req)
	aiReply(c, data, err)
}

func (h *Handler) AIHistory(c *gin.Context) {
	page, e1 := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, e2 := strconv.Atoi(c.DefaultQuery("per_page", "20"))
	if e1 != nil || e2 != nil || page < 1 || page > 2147483647 || size < 1 || size > 100 {
		invalidAIRequest(c)
		return
	}
	data, total, err := h.svc.AI.History(c.Request.Context(), c.Param("key"), page, size)
	if err != nil {
		aiReply(c, nil, err)
		return
	}
	c.JSON(200, dto.SuccessPaginated(data, page, size, total))
}

func (h *Handler) AIHistoryItem(c *gin.Context) {
	v, err := strconv.ParseUint(c.Param("version"), 10, 64)
	if err != nil || v == 0 {
		invalidAIRequest(c)
		return
	}
	data, err := h.svc.AI.HistoryItem(c.Request.Context(), c.Param("key"), v)
	aiReply(c, data, err)
}
