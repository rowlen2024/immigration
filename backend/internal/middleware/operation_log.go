package middleware

import (
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"

	"mygo-immigration/backend/internal/model"

	"github.com/gin-gonic/gin"
)

type operation struct {
	module, action string
}

// 仅匹配注册过的业务路由模板。查询、预览、模型调用和政策知识库不采集。
var specialOperations = map[string]operation{
	"POST /api/v1/auth/login":                                      {"auth", "login"},
	"PUT /api/v1/admin/me/password":                                {"users", "password"},
	"PUT /api/v1/admin/roles/:id/permissions":                      {"roles", "permissions"},
	"PUT /api/v1/admin/home-config":                                {"homepage", "update"},
	"PUT /api/v1/admin/site-config":                                {"site_settings", "update"},
	"PUT /api/v1/admin/ai-settings":                                {"ai_settings", "update"},
	"PUT /api/v1/admin/ai-writing/skills/:key/draft":               {"ai_skills", "draft"},
	"POST /api/v1/admin/ai-writing/skills/:key/publish":            {"ai_skills", "publish"},
	"POST /api/v1/admin/ai-writing/skills/:key/rollback":           {"ai_skills", "rollback"},
	"POST /api/v1/admin/ai-corrections/tasks/:id/save":             {"pages", "correction"},
	"PUT /api/v1/admin/pages/:id/status":                           {"pages", "status"},
	"PUT /api/v1/admin/pages/:id/seo":                              {"pages", "seo"},
	"POST /api/v1/admin/pages/:id/projects":                        {"pages", "link"},
	"PUT /api/v1/admin/projects/:id/unpublish":                     {"projects", "unpublish"},
	"PUT /api/v1/admin/projects/:id/compare-config":                {"projects", "compare"},
	"POST /api/v1/admin/projects/:id/news":                         {"projects", "link"},
	"DELETE /api/v1/admin/projects/:id/news/:page_id":              {"projects", "unlink"},
	"PUT /api/v1/admin/project-categories/:id/projects/:projectId": {"project-categories", "sort"},
	"POST /api/v1/admin/media/upload":                              {"media", "upload"},
	"POST /api/v1/admin/media/cleanup":                             {"media", "cleanup"},
}

func matchOperation(method, path string) operation {
	if method != "POST" && method != "PUT" && method != "DELETE" {
		return operation{}
	}
	if op, ok := specialOperations[method+" "+path]; ok {
		return op
	}
	resource, ok := strings.CutPrefix(path, "/api/v1/admin/")
	if !ok {
		return operation{}
	}
	resource = strings.TrimPrefix(resource, "projects/:id/")
	module, param, _ := strings.Cut(resource, "/")
	switch module {
	case "users", "roles", "projects", "project-categories", "pages", "faqs", "cases", "lawyers", "navigation", "leads", "media",
		"requirements", "cost-items", "timeline-phases", "advantages", "testimonials":
		switch {
		case method == "POST" && param == "":
			return operation{module, "create"}
		case method == "PUT" && strings.HasPrefix(param, ":"):
			return operation{module, "update"}
		case method == "DELETE" && strings.HasPrefix(param, ":"):
			return operation{module, "delete"}
		}
	}
	return operation{}
}

// OperationLog 在认证和授权前挂载，拒绝、参数错误和业务失败也只写一条。
func OperationLog(record func(*model.OperationLog), trustRealIP bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		op := matchOperation(c.Request.Method, c.FullPath())
		if op.module == "" {
			c.Next()
			return
		}

		entry := model.OperationLog{Target: op.module, Action: op.action, IP: operationIP(c, trustRealIP)}
		info := &entry.Details
		info.Client = operationClient(c.Request.UserAgent())
		completed := false
		// 仅从返回对象的操作提取编号和名称，不缓存请求体、响应或上传文件。
		switch op.action {
		case "create", "update", "upload", "correction", "cleanup":
			if op.module != "leads" && op.module != "site_settings" && op.module != "homepage" && op.module != "ai_settings" {
				c.Writer = &operationWriter{ResponseWriter: c.Writer, entry: &entry}
			}
		}
		defer func() {
			if id := c.GetUint64("user_id"); id != 0 {
				entry.OperatorID = &id
			}
			info.Operator = shortLabel(c.GetString("username"))
			if !completed || c.Writer.Status() < 200 || c.Writer.Status() >= 300 {
				info.Result = "failed"
			} else if info.Result == "" {
				info.Result = "success"
			}
			identifyTarget(c, &entry)
			record(&entry)
		}()
		c.Next()
		completed = true
	}
}

func numberID(value string) *uint64 {
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil || id == 0 {
		return nil
	}
	return &id
}

func identifyTarget(c *gin.Context, entry *model.OperationLog) {
	info := &entry.Details
	switch entry.Action {
	case "password", "login":
		entry.TargetID = entry.OperatorID
		info.Object = info.Operator
		if entry.Action == "login" && info.Operator == "" {
			info.Object = shortLabel(c.GetString("login_account"))
		}
	case "correction":
		if entry.TargetID == nil {
			if id := numberID(c.Param("id")); id != nil {
				info.Object = fmt.Sprintf("纠错任务 #%d", *id)
			}
		}
	case "sort", "unlink":
		entry.TargetID = numberID(c.Param("id"))
		if id := numberID(c.Param("projectId")); id != nil {
			info.Object = fmt.Sprintf("项目 #%d", *id)
		}
		if id := numberID(c.Param("page_id")); id != nil {
			info.Object = fmt.Sprintf("新闻 #%d", *id)
		}
	default:
		if entry.Target == "ai_skills" {
			info.Object = shortLabel(c.Param("key"))
			return
		}
		if entry.Target == "site_settings" {
			id := uint64(1)
			entry.TargetID = &id
			return
		}
		if strings.Contains(c.FullPath(), "/projects/:id/") && entry.Target != "projects" {
			if id := numberID(c.Param("id")); id != nil {
				parent := fmt.Sprintf("项目 #%d", *id)
				if info.Object != "" {
					parent += " · " + info.Object
				}
				info.Object = parent
			}
		}
		if entry.TargetID == nil && entry.Action != "create" && len(c.Params) > 0 {
			entry.TargetID = numberID(c.Params[len(c.Params)-1].Value)
		}
	}
}

func shortLabel(value string) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) > 128 {
		return string(runes[:128]) + "…"
	}
	return string(runes)
}

// Gin 的 JSON 响应一次写出。只解析成功响应所需字段，解析失败仍原样返回。
type operationWriter struct {
	gin.ResponseWriter
	entry *model.OperationLog
}

func (w *operationWriter) Write(body []byte) (int, error) {
	if w.Status() >= 200 && w.Status() < 300 {
		var reply struct {
			Data struct {
				ID                                     uint64
				PageID                                 uint64 `json:"page_id"`
				Name, Title, Username, Label, Question string
				OriginalName                           string `json:"original_name"`
				Deleted                                int
				Failed                                 []json.RawMessage
			}
		}
		if json.Unmarshal(body, &reply) == nil {
			data := reply.Data
			if w.entry.Action == "correction" {
				data.ID = data.PageID
			}
			if data.ID != 0 {
				w.entry.TargetID = &data.ID
			}
			for _, value := range []string{data.Name, data.Title, data.Username, data.Label, data.Question, data.OriginalName} {
				if value != "" {
					w.entry.Details.Object = shortLabel(value)
					break
				}
			}
			if w.entry.Action == "cleanup" {
				w.entry.Details.Object = fmt.Sprintf("媒体 %d 项", data.Deleted+len(data.Failed))
				if len(data.Failed) > 0 {
					w.entry.Details.Result = "partial"
					if data.Deleted == 0 {
						w.entry.Details.Result = "failed"
					}
				}
			}
		}
	}
	return w.ResponseWriter.Write(body)
}

func operationIP(c *gin.Context, trustRealIP bool) string {
	peer := net.ParseIP(c.RemoteIP())
	// Compose 只有 Nginx 对外暴露端口，X-Real-IP 由它覆盖。直连不采信转发头。
	if trustRealIP && peer.IsPrivate() {
		if ip := net.ParseIP(c.GetHeader("X-Real-IP")); ip != nil {
			return ip.String()
		}
	}
	if peer == nil {
		return ""
	}
	return peer.String()
}

func operationClient(ua string) string {
	os, browser := "未知系统", "未知浏览器"
	switch {
	case strings.Contains(ua, "Windows"):
		os = "Windows"
	case strings.Contains(ua, "Android"):
		os = "Android"
	case strings.Contains(ua, "iPhone"), strings.Contains(ua, "iPad"):
		os = "iOS"
	case strings.Contains(ua, "Macintosh"):
		os = "macOS"
	case strings.Contains(ua, "Linux"):
		os = "Linux"
	}
	switch {
	case strings.Contains(ua, "MicroMessenger/"):
		browser = "微信"
	case strings.Contains(ua, "Edg/"), strings.Contains(ua, "EdgiOS/"), strings.Contains(ua, "EdgA/"):
		browser = "Edge"
	case strings.Contains(ua, "OPR/"):
		browser = "Opera"
	case strings.Contains(ua, "Firefox/"), strings.Contains(ua, "FxiOS/"):
		browser = "Firefox"
	case strings.Contains(ua, "Chrome/"), strings.Contains(ua, "CriOS/"):
		browser = "Chrome"
	case strings.Contains(ua, "Safari/"):
		browser = "Safari"
	}
	return os + " / " + browser
}
