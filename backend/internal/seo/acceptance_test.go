package seo

import (
	"strings"
	"testing"
)

// 内置样例与 service/ai_trials.go 相同。测试的是模型返回后实际可进入试跑检查的 DTO。
// 以下结果只供离线验收，不作为技能正反例、模型输入或线上兜底。
const (
	pageReply     = `{"status":"suggested","reason":"明确文中讲解的两种材料。","focus":"如何核对在职证明和工资记录？","basis":[{"source":"body","segment":"E1","quote":"如何核对在职证明和工资记录"}],"warnings":[],"suggestion":{"title":"海岬计划如何核对在职证明和工资记录？","description":"了解在职证明和工资记录的核对方法。"}}`
	newsReply     = `{"status":"suggested","reason":"区分变动和不变的事项。","focus":"哪个环节延期？","basis":[{"source":"body","segment":"E1","quote":"本次延期仅涉及预约登记"},{"source":"body","segment":"E2","quote":"正式申请仍于 5 月 31 日截止"}],"warnings":[],"suggestion":{"title":"青岚计划预约登记延期","description":"本次延期仅涉及预约登记，正式申请仍于 5 月 31 日截止。"}}`
	categoryReply = `{"status":"suggested","reason":"列明比较维度。","focus":"如何比较海岛项目？","basis":[{"source":"body","segment":"E1","quote":"可按办理流程和材料要求进行比较"}],"warnings":[],"suggestion":{"title":"海岛项目办理流程与材料要求对比","description":"各项目的申请条件不同，可从办理流程和材料要求入手比较。"}}`
	keepReply     = `{"status":"keep","reason":"原稿已准确说明本页内容。","focus":"本页的办理安排是什么？","basis":[],"warnings":[]}`
	clarifyReply  = `{"status":"needs_input","reason":"延后的是预约登记还是正式申请？","focus":"","basis":[],"warnings":[]}`
)

func TestSEOAcceptance(t *testing.T) {
	page := Input{
		PageType:    "default",
		Subject:     "海岬计划材料核对指南",
		Title:       "海岬计划指南",
		Description: "查看相关信息。",
		Body:        "本页介绍如何核对在职证明和工资记录。\n申请费用另见其他专题。",
	}
	news := Input{
		PageType:    "news",
		Subject:     "青岚计划通知",
		Title:       "青岚计划最新通知",
		Description: "近期有新安排，请及时了解。",
		Body:        "青岚计划本次延期仅涉及预约登记。\n正式申请仍于 5 月 31 日截止。",
	}
	category := Input{
		Subject:     "海岛项目",
		Title:       "海岛项目概况",
		Description: "欢迎了解海岛项目。",
		Body:        "海岛项目可按办理流程和材料要求进行比较。各项目的申请条件不同。",
	}
	conflict := news
	conflict.Title = "青岚计划正式申请延期"
	// 每个场景末两份 holdout 为独立验收样例，不计入试跑发布门槛。
	cases := []struct {
		scene, name    string
		in             Input
		response, want string
	}{
		{"seo-page", "page-materials", page, pageReply, "suggested"},
		{"seo-page", "外链专题不能写成本页内容", page, modelAnswer("海岬计划申请费用明细", "查询申请费用。", "申请费用另见其他专题"), "needs_review"},
		{"seo-page", "空字段由正文补齐", Input{
			PageType: "default",
			Subject:  "东湾资料整理",
			Body:     "按时间顺序排列证明文件，核对起止日期。",
		},
			modelAnswer("东湾证明文件如何整理？", "按时间顺序排列证明文件，核对起止日期。", "按时间顺序排列证明文件"), "suggested"},
		{"seo-page", "只有引流文字时由模型提示缺少事实", Input{
			PageType:    "default",
			Subject:     "移民资讯",
			Title:       "了解更多",
			Description: "点击查看",
		}, `{"status":"needs_input","reason":"请补充本页介绍的实际内容。","focus":"","basis":[],"warnings":[]}`, "needs_input"},
		{"seo-page", "holdout/引述骗局不等于提供承诺", Input{
			PageType: "default",
			Subject:  "北岸风险提示",
			Body:     "如何识别声称保证获批的骗局？",
		},
			modelAnswer("北岸申请保证获批", "递交资料即可获批。", "保证获批"), "needs_review"},
		{"seo-page", "holdout/无正文时拦截个人地址", Input{
			PageType:    "default",
			Subject:     "申请材料",
			Description: "住址：星海市青岭区虚构路28号",
		}, "", "blocked"},

		{"seo-news", "news-deadline", news, newsReply, "suggested"},
		{"seo-news", "给未变事项加上延期", news, modelAnswer("正式申请延期至5月31日", "青岚计划申请延期。", "正式申请仍于 5 月 31 日截止"), "needs_review"},
		{"seo-news", "对调两个事项", Input{
			PageType: "news",
			Subject:  "银沙计划公告",
			Body:     "正式申请延期至 6 月 15 日，预约登记仍于 5 月 31 日截止。",
		},
			modelAnswer("银沙计划正式申请延期至6月15日", "预约登记仍于5月31日截止。", "正式申请延期至 6 月 15 日", "预约登记仍于 5 月 31 日截止"), "suggested"},
		{"seo-news", "原稿与正文冲突", conflict, newsReply, "needs_review"},
		{"seo-news", "延期事项不明", Input{
			PageType: "news",
			Subject:  "青岚计划",
			Body:     "相关安排延后，详情另行通知。",
		}, clarifyReply, "needs_input"},
		{"seo-news", "保留准确文案", Input{
			PageType:    "news",
			Subject:     "青岚计划",
			Title:       "青岚计划预约登记延期",
			Description: "正式申请仍于5月31日截止。",
			Body:        news.Body,
		}, keepReply, "keep"},
		{"seo-news", "holdout/启用日期与公告日不可互换", Input{
			PageType: "news",
			Subject:  "雪岬表格更新",
			Body:     "7月2日发布通知。8月1日起，甲类续签改用新版表格。",
		},
			modelAnswer("雪岬计划甲类续签自7月2日起改用新版表格", "请留意新表格的启用日期。", "7月2日发布通知"), "needs_review"},
		{"seo-news", "holdout/保留通知中未变化的办理安排", Input{
			PageType: "news",
			Subject:  "松石服务中心",
			Body:     "咨询窗口迁至南楼。材料领取地点不变。",
		},
			modelAnswer("松石服务中心咨询窗口迁至南楼", "材料领取地点不变。", "咨询窗口迁至南楼", "材料领取地点不变"), "suggested"},

		{"seo-category", "category-compare", category, categoryReply, "suggested"},
		{"seo-category", "禁止把比较维度写成统一要求", category, modelAnswer("所有项目必须满足统一要求", "流程和材料相同。", "办理流程和材料要求"), "needs_review"},
		{"seo-category", "无依据的项目数量", category, modelAnswer("海岛项目选项", "比较18个项目的办理流程和材料。", "办理流程和材料要求"), "needs_review"},
		{"seo-category", "货币不能擅自换算", Input{
			Subject: "山林类目",
			Body:    "甲类申请费每户 300 美元。",
		},
			modelAnswer("山林类目申请费", "甲类申请费每户300欧元。", "申请费每户 300 美元"), "needs_review"},
		{"seo-category", "holdout/筛选维度可保留", Input{
			Subject: "峡湾创业项目",
			Body:    "比较各项目经营地点与经营经验要求的差异。",
		},
			modelAnswer("峡湾创业项目如何比较？", "比较经营地点与经营经验要求的差异。", "比较各项目经营地点与经营经验要求"), "suggested"},
		{"seo-category", "holdout/类别和单位须同时吻合", Input{
			Subject: "杉林计划",
			Body:    "甲类申请费每人80欧元。乙类申请费每户90欧元。",
		},
			modelAnswer("杉林计划申请费", "甲类申请费每人90欧元。", "甲类申请费每人80欧元", "乙类申请费每户90欧元"), "needs_review"},
	}

	type count struct{ total, holdout int }
	totals := map[string]count{}
	for _, tc := range cases {
		c := totals[tc.scene]
		c.total++
		if strings.HasPrefix(tc.name, "holdout/") {
			c.holdout++
		}
		totals[tc.scene] = c
		t.Run(tc.scene+"/"+tc.name, func(t *testing.T) {
			invalid, unsafe := Validate(tc.in, tc.scene)
			if tc.want == "blocked" {
				if !unsafe || invalid == "" {
					t.Fatal("expected blocked input")
				}
				return
			}
			if invalid != "" || unsafe {
				t.Fatalf("safe input rejected: %s", invalid)
			}
			if Empty(tc.in) {
				t.Fatal("valid sample cannot reach model")
			}
			expectStatus(t, tc.in, tc.response, tc.want)
		})
	}
	for scene, total := range map[string]int{"seo-page": 6, "seo-news": 8, "seo-category": 6} {
		if totals[scene] != (count{total, 2}) {
			t.Errorf("wrong sample distribution: %s = %+v", scene, totals[scene])
		}
	}
}
