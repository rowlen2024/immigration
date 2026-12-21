package service

import (
	"slices"
	"testing"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/seo"
)

func coverageSample(text string) seo.BodyInput {
	return seo.BodyInput{Subject: "第一次咨询前如何整理工作经历？", Blocks: []seo.BodyBlock{{ID: "B1", Kind: "paragraph", Text: text}}}
}

func contextReviews(in seo.BodyInput) []coverageReview {
	var out []coverageReview
	for _, u := range coverageUnits(in) {
		out = append(out, coverageReview{ref: u.ref, text: u.text, verdict: "context"})
	}
	return out
}

func TestWritingCoverageFullText(t *testing.T) {
	in := coverageSample("建议把简历与证明放在一起。逐段对照公司名称。")
	in.Blocks[0].Heading = "第 1 步，准备材料"
	in.Blocks = append(in.Blocks,
		seo.BodyBlock{ID: "B2", Kind: "table_row", Text: "阶段 / 文件"},
		seo.BodyBlock{ID: "B3", Kind: "readonly", Text: "请留存原始文件。"},
		seo.BodyBlock{ID: "B4", Kind: "faq", Text: "配偶能否工作？"})
	reviews := contextReviews(in)
	want := []string{"H1", "B1.H", "B1.S1", "B1.S2", "B2.S1", "B3.S1", "B4.S1"}
	if out := checkWritingCoverage(in, reviews, nil); out.status != "no_policy" || out.total != len(want) || out.assessed != out.total {
		t.Fatalf("普通稿误拦截 %+v", out)
	}
	for i, ref := range want {
		short := slices.Delete(slices.Clone(reviews), i, i+1)
		if out := checkWritingCoverage(in, short, nil); out.status != "incomplete" || !slices.Equal(out.missing, []string{ref}) || out.assessed != out.total-1 {
			t.Errorf("漏审 %s: %+v", ref, out)
		}
	}
	for _, extra := range []coverageReview{reviews[0], {ref: "B9.S1", text: "新增", verdict: "context"}} {
		if out := checkWritingCoverage(in, append(reviews, extra), nil); out.status != "incomplete" {
			t.Errorf("重复或未知位置 %+v", out)
		}
	}
	for _, alter := range []func(*seo.BodyInput){
		func(v *seo.BodyInput) { v.Partial = true },
		func(v *seo.BodyInput) { v.Subject += "新版" },
		func(v *seo.BodyInput) { v.Blocks[0].Heading += "修订" },
		func(v *seo.BodyInput) { v.Blocks[0].Text = "" },
		func(v *seo.BodyInput) { v.Blocks[2].Text += "无需许可。" },
		func(v *seo.BodyInput) { v.Blocks = nil },
	} {
		v := in
		v.Blocks = slices.Clone(in.Blocks)
		alter(&v)
		if out := checkWritingCoverage(v, reviews, nil); out.status != "incomplete" {
			t.Errorf("过时审核 %+v", out)
		}
	}
}

func TestWritingCoverageSeedCounterexamples(t *testing.T) {
	for _, row := range readPolicySeeds(t) {
		in := coverageSample(row.Draft.Counterexample)
		in.Subject = row.Draft.Title
		// 反例即使由模型标为支持、并附上同一资料的真实短引，仍须逐字匹配完整结论。
		proof := policy.Check{ID: "K1V1", Version: 1, Conditions: row.Draft.Conditions, Exceptions: row.Draft.Exceptions, Conclusion: row.Draft.Conclusion, Sources: row.Draft.Sources}
		if coverageSupported(coverageUnit{ref: "B1.S1", text: row.Draft.Counterexample}, row.Draft.Counterexample, []string{proof.ID}, []policy.Check{proof}) {
			t.Errorf("反例冒用同一政策 %s", row.Key)
		}
	}
	// 模型误把具体断言归为普通经验的路径独立回放，不依赖某个批次的固定政策键。
	for _, text := range []string{
		"用两套普通住宅凑足门槛，或写成全希腊25万欧元即可购房申请。",
		"仅凭公司注册资本或积分即可跳过准证薪资要求。",
		"沿用500万日元门槛招揽所有新申请，或称雇员与资本金仅须二选一。",
		"创业者获批后配偶无需购买保险。",
	} {
		in := coverageSample(text)
		if out := checkWritingCoverage(in, contextReviews(in), nil); out.status != "missing_evidence" || !slices.Contains(out.unverified, "B1.S1") {
			t.Errorf("漏放 %s: %+v", text, out)
		}
	}
}

func TestWritingCoverageNoEvidence(t *testing.T) {
	for _, claim := range []string{
		"获批后办理银行开户需要提供住址资料。", "获批后开立银行账户需要提供住址资料。", "获批后去银行开个账户需要提供住址资料。",
		"可在三个月内办理。", "每年收费５，０００ 欧元。", "收取＄２０。", "申请费为3000", "配偶可自由工作。",
		"子女不得受雇。", "无需担保。", "无需提交证明。", "本机构承诺一定能获批。", "我们累计服务上千个家庭。", "官方指定代理。",
		"我们不能保证获批，但可确保通过。", "不保证获批，无需提交证明。",
	} {
		in := coverageSample(claim)
		in.Subject = claim
		in.Blocks[0].Heading = claim
		if out := checkWritingCoverage(in, contextReviews(in), nil); out.status != "missing_evidence" || len(out.unverified) != 3 {
			t.Errorf("漏放 %q: %+v", claim, out)
		}
	}
	in := coverageSample("家庭成员 / 5000")
	in.Blocks[0].Kind = "table_row"
	if out := checkWritingCoverage(in, contextReviews(in), nil); out.status != "missing_evidence" {
		t.Errorf("未核对表格数额 %+v", out)
	}
	in = coverageSample("我们不能保证获批。")
	if out := checkWritingCoverage(in, contextReviews(in), nil); out.status != "no_policy" {
		t.Errorf("否认承诺被误判 %+v", out)
	}
}

func TestWritingCoverageFullConclusions(t *testing.T) {
	for _, row := range readPolicySeeds(t) {
		r := row.Draft
		in := coverageSample(r.Conclusion)
		c := policy.Check{ID: "p", Version: 1, Conclusion: r.Conclusion, Conditions: r.Conditions, Exceptions: r.Exceptions, Sources: r.Sources}
		reviews := contextReviews(in)
		verified := map[string][]policy.Check{}
		for i := 1; i < len(reviews); i++ {
			reviews[i].verdict = "supported"
			reviews[i].evidenceIDs = []string{"p"}
			verified[reviews[i].ref] = []policy.Check{c}
		}
		if out := checkWritingCoverage(in, reviews, verified); out.status != "supported" {
			t.Errorf("完整条件及例外被误拦 %s: %+v", row.Key, out)
		}
	}
}

func TestWritingCoverageBoundEvidence(t *testing.T) {
	c := policy.Check{ID: "p1", Version: 1, Conditions: "申请人", Exceptions: "无", Conclusion: "申请人须缴1000港元。", Sources: []policy.Source{{Quote: "提交申请须缴1000港元。"}}}
	check := func(text string, evidence policy.Check, ref string, ids []string, want string) {
		t.Helper()
		in := coverageSample(text)
		reviews := contextReviews(in)
		verified := map[string][]policy.Check{ref: {evidence}}
		for i := 1; i < len(reviews); i++ {
			reviews[i].verdict, reviews[i].evidenceIDs = "supported", ids
			if i > 1 {
				verified[reviews[i].ref] = []policy.Check{evidence}
			}
		}
		if out := checkWritingCoverage(in, reviews, verified); out.status != want {
			t.Errorf("%q %+v want %s", text, out, want)
		}
	}
	ids := []string{"p1"}
	check(c.Conclusion, c, "B1.S1", ids, "supported")
	check(c.Conclusion, c, "B2.S1", ids, "missing_evidence")
	for _, text := range []string{"申请人须缴100港元。", "申请人须缴1000欧元。", "申请人无需缴1000港元。", "配偶须缴1000港元。", "申请人须缴1000港元，当然获批。"} {
		check(text, c, "B1.S1", ids, "missing_evidence")
	}
	for _, fake := range [][]string{nil, {"p2"}, {"p1", "p1"}, {"p1", "p2"}} {
		check(c.Conclusion, c, "B1.S1", fake, "missing_evidence")
	}
	c.Exceptions = "未成年申请人除外"
	check(c.Conclusion, c, "B1.S1", ids, "missing_evidence")
	c.Conclusion += "未成年申请人除外。"
	check(c.Conclusion, c, "B1.S1", ids, "supported")
	check("申请人须缴1000港元。", c, "B1.S1", ids, "missing_evidence")
	c.Conditions = "主申请人"
	check(c.Conclusion, c, "B1.S1", ids, "missing_evidence")
	c.Conditions, c.Exceptions = "无", "无"
	c.Conclusion = "保证获批。"
	check(c.Conclusion, c, "B1.S1", ids, "missing_evidence")
	c.Conclusion, c.Sources = "申请人须缴1000港元。", nil
	check(c.Conclusion, c, "B1.S1", ids, "missing_evidence")
}
