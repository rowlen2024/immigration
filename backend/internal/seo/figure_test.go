package seo

import "testing"

// 测试内容故意存在差异。SEO 只返回候选，数字、适用对象、日期和原稿冲突由编辑判断。
func TestSEOManualDecision(t *testing.T) {
	for _, tc := range []struct{ original, source, description string }{
		{"C类说明", "C类办理时长为3个月。", "办理时长为3个月。"},
		{"类别说明", "按条件区分A、B、C三类。", "仅供A、B、D类参考。"},
		{"首次延期36个月", "首次延期24个月。", "首次延期30个月。"},
		{"预约登记延期", "仅预约登记延期，正式申请时间不变。", "正式申请延期。"},
		{"材料说明", "换雇主是否需要离职？", "提前30天申请。"},
		{"费用介绍", "申请费为1,200港元。", "申请费为200港元。"},
		{"条件对比", "首次签发时未满16岁。", "申请时未满16岁。"},
		{"项目对比", "各项目的申请条件不同。", "各项目的申请条件相同。"},
	} {
		t.Run(tc.original, func(t *testing.T) {
			in := Input{PageType: "news", Title: tc.original, Description: "原描述", Body: tc.source}
			r := expectStatus(t, in, modelAnswer("新标题", tc.description, tc.source), "suggested")
			if !r.Apply.Title.Allowed || !r.Apply.Description.Allowed || len(r.Issues) != 0 {
				t.Fatalf("事实差异不应阻止单项采用或产生审核任务: %+v", r)
			}
			expectStatus(t, in, keepReply, "keep")
		})
	}
}
