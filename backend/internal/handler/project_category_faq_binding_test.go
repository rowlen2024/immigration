package handler

import (
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"

	"github.com/gin-gonic/gin"
)

// reflectTypeField 按字段名取结构体字段的反射信息。
func reflectTypeField(v interface{}, name string) (reflect.StructField, bool) {
	t := reflect.TypeOf(v)
	for i := 0; i < t.NumField(); i++ {
		if t.Field(i).Name == name {
			return t.Field(i), true
		}
	}
	return reflect.StructField{}, false
}

// TestProjectCategoryGuideQuestionsBinding 验证类目页 FAQ 的长度校验逐项生效。
//
// 背景：guide_questions 是切片字段，gin 的 binding 校验默认只校验切片本身，
// 不会逐项校验元素。缺少 dive 时，元素上的 max=200 / max=2000 完全形同虚设，
// 超长问题与答案会一路入库，最终渲染到页面上。
func TestProjectCategoryGuideQuestionsBinding(t *testing.T) {
	longTitle := strings.Repeat("问", 201)   // 超长问题（上限 200）
	longAnswer := strings.Repeat("答", 2001) // 超长答案（上限 2000）

	tests := []struct {
		name      string
		questions []dto.CategoryGuideQuestion
		valid     bool
	}{
		{
			name:      "合法内容",
			questions: []dto.CategoryGuideQuestion{{Title: "什么是 EB-5？", Answer: "EB-5 是美国投资移民项目。"}},
			valid:     true,
		},
		{
			name:      "空切片",
			questions: nil,
			valid:     true,
		},
		{
			name:      "问题正好 200 字",
			questions: []dto.CategoryGuideQuestion{{Title: strings.Repeat("问", 200), Answer: "答案"}},
			valid:     true,
		},
		{
			name:      "答案正好 2000 字",
			questions: []dto.CategoryGuideQuestion{{Title: "问题", Answer: strings.Repeat("答", 2000)}},
			valid:     true,
		},
		{
			name:      "问题超长",
			questions: []dto.CategoryGuideQuestion{{Title: longTitle, Answer: "答案"}},
			valid:     false,
		},
		{
			name:      "答案超长",
			questions: []dto.CategoryGuideQuestion{{Title: "问题", Answer: longAnswer}},
			valid:     false,
		},
		{
			name:      "缺少问题",
			questions: []dto.CategoryGuideQuestion{{Title: "", Answer: "答案"}},
			valid:     false,
		},
		{
			name:      "缺少答案",
			questions: []dto.CategoryGuideQuestion{{Title: "问题", Answer: ""}},
			valid:     false,
		},
		{
			name: "第二条超长（逐项校验）",
			questions: []dto.CategoryGuideQuestion{
				{Title: "正常问题", Answer: "正常答案"},
				{Title: longTitle, Answer: "答案"},
			},
			valid: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = makePostRequest("/api/v1/admin/project-categories", dto.SaveProjectCategoryRequest{
				Name:           "投资移民",
				Slug:           "investment",
				GuideQuestions: tt.questions,
			})

			var req dto.SaveProjectCategoryRequest
			err := c.ShouldBindJSON(&req)
			if (err == nil) != tt.valid {
				t.Fatalf("FAQ 校验结果不符合契约：期望 valid=%v，实际 err=%v", tt.valid, err)
			}
		})
	}
}

// TestProjectCategoryGuideQuestionsDive 明确锁定 dive 标记的存在。
//
// 如果有人把 GuideQuestions 的 binding 标签里的 dive 删掉，
// 上面那个测试会安静地开始失败 —— 但这个断言会直接指出根因。
func TestProjectCategoryGuideQuestionsDive(t *testing.T) {
	field, ok := reflectTypeField(dto.SaveProjectCategoryRequest{}, "GuideQuestions")
	if !ok {
		t.Fatal("SaveProjectCategoryRequest 上找不到 GuideQuestions 字段")
	}
	tag := field.Tag.Get("binding")
	if !strings.Contains(tag, "dive") {
		t.Fatalf("GuideQuestions 的 binding 标签必须包含 dive，实际为 %q", tag)
	}
}
