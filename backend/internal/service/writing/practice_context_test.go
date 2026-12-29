//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  混合审稿时的个人安排和政策事实边界

package writing

import (
	"slices"
	"testing"
)

func TestWritingMixedPractice(t *testing.T) {
	for _, tc := range []struct {
		text          string
		requiresProof bool
	}{
		{"建议提前三个月准备申请材料。", false},
		{"建议给自己预留两周练习发音。", false},
		{"我们认为，提前两周整理资料更稳妥。", false},
		{"因此我们建议提前３周准备简历。", false},
		{"不妨将过去3个月的收支记录整理成清单。", false},
		{"假设书架预算为八百元，先列出各项支出。", false},
		{"个人偏好不能替代实地观察。", false},
		{"不能仅根据名称相似就认定是同一份文件。", false},
		{"一份记录不能解释申请人账目中的异常。", false},
		{"不能用别人的办理经历预测结果。", false},
		{"不能把获批日期当作项目完工的证明。", false},
		{"不能把在读时间视为居住期。", true},
		{"不能把电子收据当作入境凭证。", true},
		{"不必把决策简化为单个指标。", false},
		{"建议要求解释就业计划与个人选择之间的关系。", false},
		{"出勤是否构成受限制活动，应先核对适用条件，不能一律用体验解释。", true},
		{"不能仅根据名称推断申请人可以工作。", true},
		{"不能用个案预测结果，配偶不能申请。", true},
		{"单一文件解释不了原因，配偶不能申请。", true},
		{"不能凭推断判断，年报给出的占比为70%。", true},
		{"不能凭个人记录判断，办理日期为11月1日。", true},
		{"不能从个案推断结果，不过本项目保证获批。", false},
		{"不能只凭摘要判断，费用为三千元。", true},
		{"不能把收据视为具有法律效力的凭据。", true},
		{"不能凭外观推断合格，申请人享有豁免。", true},
		{"建议提前三个月提交申请。", false},
		{"申请人必须提前三个月准备申请材料。", true},
		{"建议提前三个月准备申请材料，该项费用为500元。", true},
		{"建议提前两周整理材料，入选人数为20人。", false},
		{"建议预留两周等待审批。", false},
		{"建议把过去三个月的收入计入申请年限。", true},
		{"我们认为，申请人有资格直接入境。", true},
		{"我们认为，最低投资额为50万元。", true},
		{"因此我们建议提前３周准备简历，否则不能递交。", true},
		{"我们预计，审批只需三天。", false},
		{"假设家属一同申请即可免交申请费。", true},
		{"建议提前两周准备材料就能保证获批。", false},
	} {
		t.Run(tc.text, func(t *testing.T) {
			in := coverageSample("材料必须公证。" + tc.text)
			reviews := contextReviews(in)
			reviews[1].verdict = "unverified"
			got := checkWritingCoverage(in, reviews, nil)
			want := []string{"B1.S1"}
			if tc.requiresProof {
				want = append(want, "B1.S2")
			}
			if got.assessed != 3 || got.total != 3 || got.status != "missing_evidence" || !slices.Equal(got.unverified, want) {
				t.Fatalf("期望待核 %v，实际 %+v", want, got)
			}
			reviews[2].verdict = "unverified"
			got = checkWritingCoverage(in, reviews, nil)
			if !slices.Contains(got.unverified, "B1.S2") {
				t.Fatal("模型主动提示的待核意见不能由规则静默清除")
			}
		})
	}
}

// TestWritingPersonalScheduleList 检查清单中的个人建议无需政策证据。
func TestWritingPersonalScheduleList(t *testing.T) {
	in := coverageSample("建议提前３周准备申请材料。")
	in.blocks[0].Kind = "list_item"
	if got := checkWritingCoverage(in, contextReviews(in), nil); len(got.unverified) != 0 {
		t.Fatalf("个人建议不因出现在清单中要求政策证据 %+v", got)
	}
}
