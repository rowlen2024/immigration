package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/service/lead"

	"github.com/gin-gonic/gin"
)

// handlerLeadNotifier 为 Handler 测试提供独立于邮件服务的通知依赖。
type handlerLeadNotifier struct{}

// Notify 接收咨询通知，不执行外部调用。
func (handlerLeadNotifier) Notify(model.Lead) error {
	return nil
}

// handlerMockLeadRepo 为咨询请求提供可控的仓储行为。
type handlerMockLeadRepo struct {
	findAll      func(filter repository.LeadFilter) ([]model.Lead, int64, error)
	create       func(lead *model.Lead) error
	updateStatus func(id uint64, status string, notes string) error
	delete       func(id uint64) error
}

func (m *handlerMockLeadRepo) FindAll(filter repository.LeadFilter) ([]model.Lead, int64, error) {
	if m.findAll != nil {
		return m.findAll(filter)
	}
	return nil, 0, nil
}
func (m *handlerMockLeadRepo) Create(lead *model.Lead) error {
	if m.create != nil {
		return m.create(lead)
	}
	return nil
}
func (m *handlerMockLeadRepo) UpdateStatus(id uint64, status string, notes string) error {
	if m.updateStatus != nil {
		return m.updateStatus(id, status, notes)
	}
	return nil
}
func (m *handlerMockLeadRepo) Delete(id uint64) error {
	if m.delete != nil {
		return m.delete(id)
	}
	return nil
}

func TestLeadHandler_CreateLead_Success(t *testing.T) {
	mockRepo := &handlerMockLeadRepo{
		create: func(lead *model.Lead) error {
			lead.ID = 99
			return nil
		},
	}

	leadSvc := lead.New(mockRepo, &handlerMockProjectRepo{}, handlerLeadNotifier{})
	h := &Handler{svc: &service.Service{Lead: leadSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makePostRequest("/api/v1/leads", dto.LeadRequest{
		Name:    "John Doe",
		Phone:   "1234567890",
		Email:   "john@example.com",
		Message: "Interested in immigration",
	})

	h.CreateLead(c)

	if w.Code != http.StatusCreated {
		t.Errorf("expected status 201, got %d, body: %s", w.Code, w.Body.String())
	}

	var resp dto.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if resp.Code != 200 {
		t.Errorf("expected response code 200, got %d", resp.Code)
	}
}

func TestLeadHandler_CreateLead_InvalidJSON(t *testing.T) {
	h := &Handler{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/leads", nil)
	c.Request.Header.Set("Content-Type", "application/json")

	h.CreateLead(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for invalid JSON, got %d", w.Code)
	}
}

func TestLeadHandler_CreateLead_MissingRequired(t *testing.T) {
	leadSvc := lead.New(&handlerMockLeadRepo{}, &handlerMockProjectRepo{}, handlerLeadNotifier{})
	h := &Handler{svc: &service.Service{Lead: leadSvc}}

	// Send a lead missing phone - the dto.LeadRequest has Phone with `binding:"required"`
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	// Use ShouldBindJSON - it will fail because phone is required
	c.Request = makePostRequest("/api/v1/leads", map[string]string{
		"name": "",
	})

	h.CreateLead(c)

	// The handler will get error from ShouldBindJSON and return 400
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for missing required fields, got %d, body: %s", w.Code, w.Body.String())
	}
}

// TestLeadProjectVisibility 核对官网提交时的项目可见性和查询失败响应。
func TestLeadProjectVisibility(t *testing.T) {
	for _, tc := range []struct {
		// slug 是表单提交的原始意向项目。
		slug string
		// status 是预期的提交结果。
		status int
	}{
		{
			slug:   "other",
			status: http.StatusCreated,
		},
		{
			slug:   "missing",
			status: http.StatusConflict,
		},
		{
			slug:   "offline",
			status: http.StatusConflict,
		},
		{
			slug:   "Online ",
			status: http.StatusConflict,
		},
		{
			slug:   "failure",
			status: http.StatusInternalServerError,
		},
	} {
		t.Run(tc.slug, func(t *testing.T) {
			saved := false
			repo := &handlerMockLeadRepo{
				create: func(row *model.Lead) error {
					saved = true
					if row.InterestedProject != tc.slug {
						t.Fatalf("意向项目被改写为 %q", row.InterestedProject)
					}
					return nil
				},
			}
			svc := lead.New(repo, leadProjectReader{}, handlerLeadNotifier{})
			h := Handler{svc: &service.Service{Lead: svc}}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = makePostRequest("/api/v1/leads", dto.LeadRequest{
				Name:              "客户",
				Phone:             "1234567890",
				InterestedProject: tc.slug,
			})
			h.CreateLead(c)
			if w.Code != tc.status || saved != (tc.status == http.StatusCreated) {
				t.Fatalf("提交状态 %d，保存 %t，响应 %s", w.Code, saved, w.Body.String())
			}
		})
	}
}

// leadProjectReader 模拟下架、排序规则宽松匹配和查询故障。
type leadProjectReader struct{}

// FindBySlugsLight 返回数据库按项目路径查到的原始记录。
func (leadProjectReader) FindBySlugsLight(slugs []string) ([]model.Project, error) {
	switch slugs[0] {
	case "failure":
		return nil, errors.New("项目查询失败")
	case "offline":
		return []model.Project{{Slug: "offline"}}, nil
	case "Online ":
		return []model.Project{{
			Slug:   "online",
			Status: 1,
		}}, nil
	default:
		return nil, nil
	}
}
