package correctionengine

import (
	"context"
	"testing"
)

func TestDeadlineReferenceRequiresJointReview(t *testing.T) {
	const quote = "原规定2026年9月30日到期。"
	const fix = "授权截至2027年9月30日。"
	for _, tc := range []struct {
		line, next, q, fix string
		risk               bool
	}{
		{quote + "在此日期前递交享受保护。", "", quote, fix, true},
		{quote, "在该期限前递交受保护。", quote, fix, true},
		{quote + "届时终止。", "", "2026", "2027", true},
		{quote + "届时终止。", "", quote, "原安排于2026年9月30日到期。", false},
		{quote + "另有政策截至2028年4月5日。在此日期前可申请。", "", quote, fix, false},
		{quote + "2026年9月30日前递交受保护。", "", quote, fix, false},
		{quote + "申请人应备齐材料。", "", quote, fix, false},
		{quote + "届时终止。", "", quote + "届时终止。", fix + "递件保护截至2026年9月30日。", false},
	} {
		if got := shiftsDeadline([]string{tc.line, tc.next}, Finding{Quote: tc.q, Fix: tc.fix}); got != tc.risk {
			t.Errorf("%q %q risk %v", tc.line, tc.next, got)
		}
	}
}

func TestServiceActionAndOpinionInContext(t *testing.T) {
	for _, tc := range []struct {
		line, quote string
		skip        bool
	}{
		{"我们的做法是对客户资产进行压力测试，模拟入境处审核逻辑。", "模拟入境处审核逻辑", true},
		{"团队会结合预算匹配项目，全程梳理材料，精准抓住 930 窗口期红利。", "精准抓住 930 窗口期红利", true},
		{"某移民针对拿到短期观察签的客户，定制方案。", "拿到短期观察签的客户", true},
		{"投资额大概率直接涨到120万，差额为40万。", "差额为40万", true},
		{"我们将为客户提供代办服务。要求申请人满18岁。", "要求申请人满18岁", false},
		{"申请条件是持有学位；本公司提供服务。", "持有学位", false},
		{"官方预计吸资950亿元", "预计吸资950亿元", false},
		{"内部准则约束所有人，后续大概率引发争议。", "约束所有人", false},
		{"我们提供全周期托管服务，熟知续签规则，提前为客户做规划。", "续签规则", false},
		{"正确验证逻辑是确认截图包含某基金认定细则", "某基金认定细则", true},
		{"90天冲刺递案：实操方案", "90天冲刺递案", true},
		{"分批打款（严控风险）", "分批打款（严控风险）", true},
	} {
		if got := serviceOrOpinion(tc.line, tc.quote, "改句"); got != tc.skip {
			t.Errorf("%q skip %v", tc.line, got)
		}
	}
}

func TestUnsafeContextWithdrawsOnlyAffectedEdit(t *testing.T) {
	const a = "原规定2026年9月30日到期。"
	const b = "材料瑕疵会导致拒签甚至撤销身份"
	const c = "房产可出租创收"
	input := Input{Lines: []string{"政策问答", a + "在此日期前递交享有保护。", b, c, "所有人"}}
	res, err := run(t.Context(), input, func(_ context.Context, _, _ string, web bool) ([]byte, error) {
		if web {
			return toolRecord(report(claim(1, a, "授权至2027年9月30日。", testLink),
				claim(2, b, "可能被拒绝入籍", testLink), claim(3, c, "不得用于共享经济模式下的短租或转租", testLink),
				claim(4, "所有人", "合格申请人", testLink)), testLink), nil
		}
		return []byte(report(`{"id":1,"action":"keep","proof":[1]}`)), nil
	}, readFixture)
	if err != nil || !res.Partial || len(res.Limits) != 3 || len(res.Findings) != 1 || res.Findings[0].Line != 4 {
		t.Fatal(err, res)
	}
}
