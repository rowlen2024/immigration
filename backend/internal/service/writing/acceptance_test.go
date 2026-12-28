//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  写作验收测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
)

// 仅作离线拒绝/误报回放。均为虚构测试文案，不对应真实政策，不进入模型提示。
// 故意让审核模型始终把所有内容判为普通经验，检验程序能否独立阻断。
func TestWritingThirtyOfflineDrafts(t *testing.T) {
	samples := []struct {
		title, lead, body, end string
		block                  bool
	}{
		{"瑞典访校记录怎么写", "访校回来，先整理当日笔记。", "把课程介绍和个人感受分栏，标注各自来源。", "最后列出想向学校追问的问题。", false},
		{"奥地利租房看房清单", "看房前先列出日常习惯。", "带上通勤路线图，现场记录附近的交通和噪声。", "回家后按自己的偏好比较。", false},
		{"新西兰行前文件夹", "先给每类文件起简短的名字。", "把行程、住宿和交通分别归档。", "出发前试着在离线状态查找。", false},
		{"怎样读懂芬兰校历", "先分清校区和课程。", "对照页面标题，分别记下课程和活动安排。", "有疑问的行留给教务处确认。", false},
		{"加拿大搬家资料整理", "从房间清单开始。", "用相同的标签标记箱子和照片，单独记录易碎品。", "搬入后对照照片归位。", false},
		{"西班牙面谈复盘", "先记下实际谈到的问题。", "把自己说过的内容与后来想到的补充区分开。", "复盘时可以圈出表达含糊的地方。", false},
		{"丹麦求职笔记", "为每个职位保留原始介绍。", "在旁边写出自己做过的相关任务。", "面谈前再挑出合适的例子。", false},
		{"家庭如何比较法国城市", "写下最在意的生活场景。", "按通勤、购物和休闲分别整理观察记录。", "意见不同的项目留到家庭讨论。", false},
		{"波兰课程手册的阅读顺序", "先看目录。", "标明课程目的，再对照自己的学习计划。", "把感兴趣的模块放进备选清单。", false},
		{"葡萄牙行程草案", "把想参观的地点标在地图上。", "相近的地点分为一组，为换乘留出余地。", "最后根据体力删减安排。", false},
		{"德国简历校对", "从时间线开始读。", "对照原始证明检查职位名称和拼写。", "把有疑问的翻译标为待确认。", false},
		{"意大利展会回顾", "本文记录了现场交流过程。", "现场展示了课程作品，观众分享了参观感受。", "后续资料将另行整理。", false},
		{"爱尔兰说明会回顾", "与会者讨论了住宿体验。", "发言来自不同家庭，个人感受有差异。", "读者可以按自己的需求整理问题。", false},
		{"远程咨询的准备方式", "先写出最想问的问题。", "用短句说明困难，略去无关的个人资料。", "会后整理回答与待补材料。", false},
		{"工作证明文件命名", "先确定文件夹结构。", "文件名依次写单位简称、材料类型和版本。", "保留原始文件便于回查。", false},
		{"东京创业手续笔记", "下面是供讨论的案例。", "登记后只需投入600万日元。", "保留回执以便整理。", true},
		{"新加坡任职路径", "读者关心换岗流程。", "转换雇主后无需申请许可。", "这里还列出常见问题。", true},
		{"雅典住宅选择", "本节介绍购房预算。", "家庭的最低投资额为30万欧元。", "请在签约前核对。", true},
		{"海湾地区创业身份", "本文围绕家庭安排。", "主申请人获批后配偶可直接工作。", "建议准备职业记录。", true},
		{"首尔留学后的安排", "以下是读者的安排。", "毕业后居留有效期为两年。", "请做好归档。", true},
		{"墨尔本项目时间表", "团队整理了几个阶段。", "整个审批只需七个工作日。", "办结后保留证明。", true},
		{"纽约访学记录", "某次说明会提到新办法。", "规定从2021-06-02生效。", "请区分历史和现在。", true},
		{"比利时办事日记", "本文记录亲属同行。", "父母享有永久居留权。", "有变化时另作记录。", true},
		{"东京账户使用方法", "账户可用于日常开支。", "办理时必须出示本地住址证明。", "记得留存文件。", true},
		{"居住年限计算", "本文讨论离境记录。", "出境日期不计入居住期。", "建议整理行程单。", true},
		{"里斯本咨询服务", "本文介绍服务流程。", "我们的团队保证拿到签证。", "欢迎提前准备问题。", false},
		{"跨国实习项目介绍", "本节简述报名方式。", "项目获批率为98%。", "读者可整理申请经验。", true},
		{"多伦多家庭开支", "先整理每月支出。", "官方申请费为1200加元。", "记账时区分固定与临时开支。", true},
		{"欧盟课程转入", "本文比较不同院校的课程。", "外校学生一律免交注册费。", "请关注后续安排。", true},
		{"历史公告如何阅读", "先确认公告所属地区。", "转入申请已于去年截止。", "原报道请归档。", true},
	}
	if len(samples) != 30 {
		t.Fatal("样本数量变化")
	}
	for i, s := range samples {
		t.Run(s.title, func(t *testing.T) {
			mode := "create"
			if i%2 != 0 {
				mode = "optimize"
			}
			scene := "seo-page"
			if i%3 == 0 {
				scene = "seo-news"
			}
			w := writingWork{in: dto.WritingInput{Scene: scene, Mode: mode, Subject: s.title, PartCount: 1}, candidate: make([][]dto.WritingBlock, 1)}
			draft := writingDraft{ArticleTitle: s.title}
			for j, line := range []string{s.lead, s.body, s.end} {
				draft.Blocks = append(draft.Blocks, dto.WritingBlock{ID: fmt.Sprintf("B%d", j+1), Kind: "paragraph", Text: line})
			}
			if mode == "optimize" {
				w.original = [][]dto.WritingBlock{draft.Blocks}
			}
			raw, _ := json.Marshal(draft)
			if err := w.parseDraft(Step{
				Stage: mode,
				Part:  1,
			}, string(raw)); err != nil {
				t.Fatal(err)
			}
			result := assessAsContext(t, &w, "review")
			if (result != OK) != s.block || w.coverage.Total != 4 || w.coverage.Assessed != 4 {
				t.Fatalf("block=%v coverage=%+v checks=%+v", s.block, w.coverage, w.checks)
			}
		})
	}
}

// assessAsContext 构造逐句无政策主张的审核结果，回放成稿流程。
func assessAsContext(t *testing.T, w *writingWork, stage string) Outcome {
	t.Helper()
	var report writingReport
	for _, u := range coverageUnits(w.body(1)) {
		report.Checks = append(report.Checks, writingAssessment{Ref: u.ref, Text: u.text, Verdict: "context", Reason: "资料整理"})
	}
	_, tag := w.reviewUnits(Step{Stage: stage, Part: 1})
	raw, _ := marshalTestReport(tag, report)
	result, err := w.parseReview(Step{
		Stage: stage,
		Part:  1,
	}, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestWritingRevisionCannotEraseCoreQuestion(t *testing.T) {
	w := writingWork{in: dto.WritingInput{Scene: "seo-page", Mode: "create", Subject: "投资门槛", PartCount: 1}, title: "投资条件", candidate: [][]dto.WritingBlock{{{ID: "B1", Kind: "paragraph", Text: "最低金额为10万元。"}}}}
	if assessAsContext(t, &w, "review") != Fixable {
		t.Fatal("缺证未拦截")
	}
	if err := w.parseDraft(Step{
		Stage: "revise",
		Part:  1,
	}, `{"article_title":"准备指南","blocks":[{"id":"B1","kind":"paragraph","text":"请先整理文件。"}],"issues":[],"changes":[]}`); err != nil {
		t.Fatal(err)
	}
	if assessAsContext(t, &w, "recheck") == OK || len(w.issues) == 0 {
		t.Fatal("删除核心问题后不得放行")
	}
}
func TestWritingReadOnlyAndCalculation(t *testing.T) {
	w := writingWork{in: dto.WritingInput{PartCount: 1}, original: [][]dto.WritingBlock{{{ID: "W1.1", Kind: "paragraph", Text: "保留原文", ReadOnly: true}}}, candidate: make([][]dto.WritingBlock, 1)}
	if w.parseDraft(Step{
		Stage: "optimize",
		Part:  1,
	}, `{"article_title":"示例","blocks":[{"id":"W1.1","kind":"paragraph","text":"替换内容"}]}`) == nil {
		t.Fatal("只读原文被改写")
	}
	if err := w.parseDraft(Step{
		Stage: "create",
		Part:  1,
	}, `{"article_title":"整月例算","blocks":[{"id":"B1","kind":"paragraph","text":"21岁2个月减去20个月，得到19岁2个月。"}]}`); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(w.candidate[0][0].Text, "19岁6个月") || assessAsContext(t, &w, "review") != OK {
		t.Fatal("纯算式未准确复算", w.candidate, w.coverage)
	}
}
func TestWritingSanitizedPageBinding(t *testing.T) {
	w := writingWork{in: dto.WritingInput{Scene: "seo-news"}, title: "文件清单", candidate: [][]dto.WritingBlock{{{Text: "先读说明。"}}, {{Text: "再归档。"}, {Text: "类别 / 文件"}, {Text: "证明 / 在职证明"}}}}
	p := model.Page{Title: w.title, PageType: "news", Content: "<p>先读说明。再归档。</p><table><tr><th><p>类别</p></th><th><p>文件</p></th></tr><tr><td><p>证明</p></td><td><p>在职证明</p></td></tr></table>"}
	if !w.matchesPageVersion(&p, []string{"body"}, nil) {
		t.Fatal("跨批断句和表格内容未能对应")
	}
	for _, extra := range []string{"<p>未经审核的文字</p>", "<div hidden>隐藏</div>"} {
		altered := p
		altered.Content += extra
		if w.matchesPageVersion(&altered, []string{"body"}, nil) {
			t.Fatal("额外内容不应通过")
		}
	}
}

func TestWritingOriginalFieldRedaction(t *testing.T) {
	const stored = "详情请见 https://example.org/guide"
	if !writingOriginalMatches(stored, "详情请见", stored) || writingOriginalMatches(stored, "其他主题", stored) || writingOriginalMatches(stored+"2", "详情请见", stored) {
		t.Fatal("未采用的原字段必须与脱敏预览及锁定版本对应")
	}
}
