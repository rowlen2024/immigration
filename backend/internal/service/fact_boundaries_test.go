package service

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

func TestV14FactMixedScopes(t *testing.T) {
	for _, tc := range []struct {
		subject, quote string
		want           []string
	}{
		{"香港进修", "受養人可受僱，子女可在港讀書。", []string{"进修/就业", "进修/就读", "受养人/中小学入学"}},
		{"香港进修", "高才通受养人可以在港工作。", []string{"人才计划/就业"}},
		{"香港进修", "加拿大受养人可在港工作。", nil},
		{"香港家庭", "来港就读人士的受养人逗留期限可以自动延长。", []string{"进修/逗留期限"}},
		{"高才通", "受养子女的逗留期限与保证人挂钩。", []string{"人才计划/逗留期限"}},
		{"香港专才", "受养子女的逗留期限与保证人挂钩。", nil},
		{"香港专才", "新雇主申请转换工作需要哪些文件？", []string{"专才/换工作", "专才/文件豁免"}},
		{"香港专才", "获批后首次登记香港身份证应在几天内办理？", []string{"专才/身份证"}},
		{"香港永久居民", "内地父母申请单程证投靠子女。", []string{"单程证/父母投靠"}},
		{"香港高才通", "一般受雇续签期限为3年。", []string{"高才通/续签", "高才通/续签期限"}},
		{"香港优才", "综合计分制一般续签期限为3+2年。", []string{"优才/续签期限"}},
		{"香港优才", "成就计分制续签期限为3+2年。", []string{"优才/成就计分制"}},
		{"香港受养子女资助学额", "出入境记录上当日往返计一天。", []string{"受养人/离港"}},
		{"香港通常居住", "暂时离港应如何判断？", []string{"通常居住/暂时离港"}},
		{"香港学校", "浸大2027/28学年本科收费为多少？", []string{"浸大/2027/28本科收费"}},
		{"香港学校", "浸大本科收费为多少？", nil},
		{"香港学校", "香港大学两年制全日制建筑学硕士招生截止到2027年1月4日。", []string{"港大/建筑学硕士资助"}},
		{"美国EB-50", "子女CSPA年龄未满21岁。", nil},
		{"美国EB-5", "领事程序排期倒退是否影响锁龄？", []string{"EB-5/CSPA", "EB-5/领事排期倒退"}},
		{"美国EB-5", "调整身份递交时遇到排期倒退。", []string{"EB-5/调整身份排期倒退"}},
	} {
		in := factSample(tc.subject, tc.quote)
		proof, err := locateFacts(in, "2026-12-20")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, a := range proof.anchors {
			got = append(got, a.query.scope.Program+"/"+a.query.scope.Topic)
			if a.ref == "" || a.block != "B1" || tc.quote[a.start:a.end] != tc.quote {
				t.Errorf("incorrect position %+v", a)
			}
		}
		if !slices.Equal(tc.want, got) {
			t.Errorf("%s %s want %v got %v", tc.subject, tc.quote, tc.want, got)
		}
	}
}

func TestV14FactHintsAndLimits(t *testing.T) {
	const ref = "B1.S1.F1"
	svc := NewPolicyService(nil)
	ctx := t.Context()
	in := factSample("新 CIES", "指定帳戶交易規則。")
	match, err := svc.MatchFacts(ctx, 9, in)
	if err != nil || len(match.Facts) != 1 || match.Facts[0].Status != "needs_input" ||
		!slices.Equal(match.Facts[0].Missing, []string{"event_date"}) || match.Facts[0].Quote != "指定帳戶交易規則。" {
		t.Fatal(match, err)
	}
	in.FactRevision = match.FactRevision
	in.Hints = []policy.FactHint{{FactRef: ref, EventDate: "2026-11-01", Historical: true}}
	_, err = svc.MatchFacts(ctx, 9, in)
	aiRequireCode(t, err, 409)
	in.FactRevision = ""
	in.Hints[0].Historical = false
	p, err := locateFacts(in, "2026-12-20")
	if err != nil || p.anchors[0].query.missing != "historical" {
		t.Fatalf("old date silently accepted: %+v %v", p, err)
	}
	for _, tc := range []struct {
		hints []policy.FactHint
		code  int
	}{
		{[]policy.FactHint{{FactRef: ref}, {FactRef: ref}}, 400},
		{[]policy.FactHint{{FactRef: "B99.S1.F1"}}, 400},
		{[]policy.FactHint{{FactRef: ref, EventDate: "2026-02-29"}}, 400},
		{[]policy.FactHint{{FactRef: ref, Historical: true}}, 400},
		{[]policy.FactHint{{FactRef: ref, Scope: policy.Scope{Program: "专才"}}}, 422},
		{[]policy.FactHint{{FactRef: ref, Scope: policy.Scope{Topic: "住宅"}}}, 422},
		{[]policy.FactHint{{FactRef: ref, Scope: policy.Scope{SubjectType: "投资者"}}}, 422},
		{[]policy.FactHint{{FactRef: ref, Scope: policy.Scope{EventType: "当前"}}}, 422},
	} {
		in.Hints = tc.hints
		_, err = svc.MatchFacts(ctx, 9, in)
		aiRequireCode(t, err, tc.code)
	}
	in = factSample("高才通与优才", "续签期限通常为三年。")
	p, err = locateFacts(in, "2026-12-20")
	if err != nil || len(p.anchors) != 1 || p.anchors[0].query.missing != "program" {
		t.Fatal(p, err)
	}
	in.Hints = []policy.FactHint{{FactRef: ref, Scope: policy.Scope{Program: "TTPS"}}}
	p, err = locateFacts(in, "2026-12-20")
	if err != nil || p.anchors[0].query.scope.Program != "高才通" || p.anchors[0].query.missing != "" {
		t.Fatal(p, err)
	}
	in.Hints[0].Program = "英国创新签证"
	_, err = locateFacts(in, "2026-12-20")
	aiRequireCode(t, err, 422)
	in = factSample("新CIES", strings.Repeat("指定账户。", 25))
	match, err = svc.MatchFacts(ctx, 9, in)
	if err != nil || match.Complete || len(match.Facts) != 24 || match.FactRevision == "" || !strings.Contains(match.Facts[23].Reason, "B1") {
		t.Fatal("silent overflow", err)
	}
	in.FactRevision = match.FactRevision
	again, err := svc.MatchFacts(ctx, 9, in)
	if err != nil || again.Complete || len(again.Facts) != 24 || !strings.Contains(again.Facts[23].Reason, "B1") {
		t.Fatal("recheck lost overflow", err)
	}
	in.FactRevision = ""
	for i := 1; i <= 13; i++ {
		in.Hints = append(in.Hints, policy.FactHint{FactRef: fmt.Sprintf("B1.S%d.F1", i), EventDate: fmt.Sprintf("2026-11-%02d", i), Historical: true})
	}
	proof, err := locateFacts(in, "2026-12-20")
	if err != nil || len(proof.anchors) != 12 || proof.overflow != "B1" {
		t.Fatal("missing scope cap", err)
	}
	in = factSample("香港家庭", "请联系 13800138000。")
	_, err = svc.MatchFacts(ctx, 9, in)
	aiRequireCode(t, err, 422)
	in = factSample("香港家庭", "<p>正文</p>")
	_, err = svc.MatchFacts(ctx, 9, in)
	aiRequireCode(t, err, 422)
}

func TestV14FactEffectiveWindowMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	svc := NewPolicyService(repository.New(tx).Policies)
	ctx := t.Context()
	const uid = uint64(67005)
	rule := examplePolicy()
	rule.Scope = policy.Scope{Jurisdiction: "香港", Program: "新CIES", Topic: "指定账户", SubjectType: "申请人", EventType: "净资产审查申请提交"}
	// Synthetic historical interval with the same inclusive/exclusive boundaries.
	rule.ValidFrom, rule.ValidUntil, rule.EffectiveOn = "2020-11-01", "2020-11-03", "2020-11-01"
	d, err := svc.Create(ctx, uid, dto.PolicyCreate{Key: "cutover-" + uuid.NewString(), Draft: &rule})
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"submit", "publish"} {
		d, err = svc.Edit(ctx, uid, d.ID, op, dto.PolicyEdit{BaseVersion: d.BaseVersion, DraftRevision: d.DraftRevision, Reviewed: true, Reason: "事件日期边界演练"})
		if err != nil {
			t.Fatal(err)
		}
	}
	in := factSample("新CIES", "指定账户交易。")
	for _, tc := range []struct{ date, status string }{
		{"2020-10-31", "unavailable"}, {"2020-11-01", "matched"}, {"2020-11-02", "matched"}, {"2020-11-03", "unavailable"},
	} {
		in.Hints = []policy.FactHint{{FactRef: "B1.S1.F1", EventDate: tc.date, Historical: true}}
		out, err := svc.MatchFacts(ctx, uid, in)
		if err != nil || len(out.Facts) != 1 || out.Facts[0].Status != tc.status {
			t.Fatalf("%s %+v %v", tc.date, out, err)
		}
	}
}
