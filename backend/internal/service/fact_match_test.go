package service

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
)

func factSample(title string, pieces ...string) FactRequest {
	in := FactRequest{BodyInput: seo.BodyInput{PageType: "news", Subject: title}}
	for i, text := range pieces {
		in.Blocks = append(in.Blocks, seo.BodyBlock{ID: fmt.Sprintf("B%d", i+1), Kind: "paragraph", Text: text})
	}
	return in
}

func TestV14StudentSponsorAndDependantAreSeparate(t *testing.T) {
	for _, tc := range []struct {
		text string
		want string
	}{
		{"保证人以就读身份获准来港时，其受养人在香港受雇前须先取得入境处处长许可。", "就业"},
		{"保证人获准来港就读时，其受养人在港就业和就读分别有什么要求？", "就业,就读"},
		{"保证人以就读身份来港，其受养人可在港就读吗？", "就读"},
	} {
		proof, err := locateFacts(factSample("来港受养人的安排", tc.text), "2026-12-20")
		if err != nil {
			t.Fatal(err)
		}
		var topics []string
		for _, a := range proof.anchors {
			if a.query.scope.Program == "进修" {
				topics = append(topics, a.query.scope.Topic)
			}
		}
		if strings.Join(topics, ",") != tc.want {
			t.Errorf("%s: %v, want %s", tc.text, topics, tc.want)
		}
	}
}

func TestFactTopicsStayWithTheirBlocks(t *testing.T) {
	for _, tc := range []struct {
		subject string
		blocks  []string
		want    []string
	}{
		{"香港专才", []string{"梳理电子签证和银行开户事项。", "电子签证如何领取？", "银行开户资料有哪些？"},
			[]string{"B2/专才/电子签证", "B3/专才/银行开户"}},
		{"香港人才申请", []string{"专才要求真实职位。", "高才通如何计算全年收入？", "优才评核准则有几项？"},
			[]string{"B1/专才/聘用", "B2/高才通/全年收入", "B3/优才/评核准则"}},
		{"美国EB-5", []string{"子女CSPA年龄如何估算？", "中国内地出生申请人怎样查表A？", "调整身份是否要求一年内办理？"},
			[]string{"B1/EB-5/CSPA", "B2/EB-5/表A", "B3/EB-5/调整身份", "B3/EB-5/一年内"}},
		{"新CIES", []string{"指定账户适用哪些交易？", "有人说“无需证明”，但申请人的净资产必须连续持有。", "投资组合应怎样记录？"},
			[]string{"B1/新CIES/指定账户", "B2/新CIES/净资产", "B3/新CIES/投资组合"}},
		{"香港大学费用", []string{"浸大2028/29学年本科收费怎样计算？", "港大建筑学硕士学费是多少？"},
			[]string{"B1/浸大/2028/29本科收费", "B2/港大/建筑学硕士资助"}},
	} {
		in := factSample(tc.subject, tc.blocks...)
		p, err := locateFacts(in, "2026-12-20")
		if err != nil || p.overflow != "" {
			t.Fatalf("%s: %v %s", tc.subject, err, p.overflow)
		}
		var got []string
		for _, a := range p.anchors {
			scope := a.query.scope
			got = append(got, a.block+"/"+scope.Program+"/"+scope.Topic)
			if scope.EventType != "当前" && a.query.missing != "event_date" {
				t.Errorf("%s: missing date accepted", a.ref)
			}
			if scope.Program == "港大" && a.query.missing != "event_type" {
				t.Error("fee information matched an unrelated admissions event")
			}
			if a.role == "quote" {
				t.Errorf("%s: ignored the claim after the quotation", a.ref)
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.subject, got, tc.want)
		}
	}
}

func TestV14FactPreviewAndReviewIsolation(t *testing.T) {
	ctx := t.Context()
	svc := NewPolicyService(nil)
	in := factSample("准备行李", "把清单放在行李箱里。", "保留一份备份。")
	in.Blocks[1].Heading = "出发前"
	match, err := svc.MatchFacts(ctx, 10, in)
	if err != nil || !match.Complete || len(match.Facts) != 0 || match.FactRevision == "" {
		t.Fatalf("empty facts %v %v", match, err)
	}
	in.FactRevision = match.FactRevision
	next, err := svc.MatchFacts(ctx, 10, in)
	if err != nil || !next.ExpiresAt.Equal(*match.ExpiresAt) {
		t.Fatal("recheck extended preview", err)
	}
	fc := &policy.FactContext{FactRevision: match.FactRevision, Bindings: []policy.FactBinding{}}
	_, err = svc.VerifyFacts(ctx, 11, in.BodyInput, fc)
	aiRequireCode(t, err, 409)
	_, err = svc.Verify(ctx, 10, "body", in.MatchText(), &policy.Context{MatchRevision: match.FactRevision})
	aiRequireCode(t, err, 409)
	_, err = svc.VerifyReview(ctx, 10, match.FactRevision, in.PageType, in.Subject, factExcerpt(in.BodyInput), false)
	aiRequireCode(t, err, 409)
	for _, change := range []func(*seo.BodyInput){
		func(b *seo.BodyInput) { b.PageType = "default" },
		func(b *seo.BodyInput) { b.Partial = true },
		func(b *seo.BodyInput) { b.Subject += "x" },
		func(b *seo.BodyInput) { b.Blocks[1].Heading = "确认" },
		func(b *seo.BodyInput) { b.Blocks[0].Text += "!" },
		func(b *seo.BodyInput) { b.Blocks[0].Kind = "table_row" },
		func(b *seo.BodyInput) { b.Blocks[0].ID = "B7" },
		func(b *seo.BodyInput) { slices.Reverse(b.Blocks) },
	} {
		copy := in.BodyInput
		copy.Blocks = slices.Clone(copy.Blocks)
		change(&copy)
		_, err = svc.VerifyFacts(ctx, 10, copy, fc)
		aiRequireCode(t, err, 409)
	}
	key, until, err := svc.IssueReview(ctx, 10, in.BodyInput, fc)
	if err != nil || key == "" || until == nil || key == fc.FactRevision {
		t.Fatal(key, err)
	}
	text := factExcerpt(in.BodyInput)
	if _, err = svc.VerifyReview(ctx, 10, key, in.PageType, in.Subject, text, false); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		uid                    uint64
		page, subject, excerpt string
		partial                bool
	}{
		{11, in.PageType, in.Subject, text, false}, {10, "default", in.Subject, text, false},
		{10, in.PageType, in.Subject + "x", text, false}, {10, in.PageType, in.Subject, text + "x", false}, {10, in.PageType, in.Subject, text, true},
	} {
		_, err := svc.VerifyReview(ctx, test.uid, key, test.page, test.subject, test.excerpt, test.partial)
		aiRequireCode(t, err, 409)
	}
	fc.FactRevision = key
	_, err = svc.VerifyFacts(ctx, 10, in.BodyInput, fc)
	aiRequireCode(t, err, 409)
	ticket := svc.matches[key]
	ticket.expires = time.Now().Add(-time.Second)
	svc.matches[key] = ticket
	_, err = svc.VerifyReview(ctx, 10, key, in.PageType, in.Subject, text, false)
	aiRequireCode(t, err, 409)
	in.FactRevision = ""
	for i := 1; i < 64; i++ {
		if _, err = svc.MatchFacts(ctx, 10, in); err != nil {
			t.Fatal(i, err)
		}
	}
	_, err = svc.MatchFacts(ctx, 10, in)
	aiRequireCode(t, err, 429)
	if _, err = svc.MatchFacts(ctx, 11, in); err != nil {
		t.Fatal(err)
	}
}

func TestV14FactWorkflowMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	svc := NewPolicyService(repository.New(tx).Policies)
	ctx := t.Context()
	const uid = uint64(67003)
	var versions []dto.PolicyDetail
	for _, topic := range []string{"就业", "就读"} {
		rule := examplePolicy()
		rule.Topic = topic
		rule.EffectiveOn = rule.ValidFrom
		d, err := svc.Create(ctx, uid, dto.PolicyCreate{Key: "fact-" + uuid.NewString(), Draft: &rule})
		if err != nil {
			t.Fatal(err)
		}
		for _, op := range []string{"submit", "publish"} {
			d, err = svc.Edit(ctx, uid, d.ID, op, dto.PolicyEdit{BaseVersion: d.BaseVersion, DraftRevision: d.DraftRevision, Reviewed: true, Reason: "隔离环境核验"})
			if err != nil {
				t.Fatal(err)
			}
		}
		versions = append(versions, d)
	}
	in := factSample("香港进修", "受养人可在港受雇。受养人可在港读书。", "受养人可在港受雇。")
	out, err := svc.MatchFacts(ctx, uid, in)
	if err != nil || len(out.Facts) != 3 || !out.Complete {
		t.Fatalf("%+v %v", out, err)
	}
	fc := policy.FactContext{FactRevision: out.FactRevision}
	for i, f := range out.Facts {
		if len(f.Checks) != 1 || f.Checks[0].ID != fmt.Sprintf("K%dV1", versions[i%2].ID) || f.Checks[0].EffectiveOn != "2020-01-01" {
			t.Fatalf("%+v", f)
		}
		fc.Bindings = append(fc.Bindings, policy.FactBinding{FactRef: f.FactRef, EvidenceIDs: checkIDs(f.Checks)})
	}
	for _, wrong := range [][]policy.FactBinding{fc.Bindings[:2], {fc.Bindings[1], fc.Bindings[0], fc.Bindings[2]}, {{FactRef: fc.Bindings[0].FactRef, EvidenceIDs: fc.Bindings[1].EvidenceIDs}, fc.Bindings[1], fc.Bindings[2]}} {
		_, err = svc.VerifyFacts(ctx, uid, in.BodyInput, &policy.FactContext{FactRevision: fc.FactRevision, Bindings: wrong})
		aiRequireCode(t, err, 409)
	}
	key, _, err := svc.IssueReview(ctx, uid, in.BodyInput, &fc)
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.VerifyReview(ctx, uid, key, in.PageType, in.Subject, factExcerpt(in.BodyInput), false)
	if err != nil || len(got) != 3 || got[0].Quote != out.Facts[0].Quote || got[1].Quote != out.Facts[1].Quote || got[2].BlockID != "B2" {
		t.Fatal(got, err)
	}
	d := versions[1]
	_, err = svc.Edit(ctx, uid, d.ID, "withdraw", dto.PolicyEdit{BaseVersion: d.BaseVersion, DraftRevision: d.DraftRevision, TargetVersion: 1, Reason: "撤回合成资料"})
	if err != nil {
		t.Fatal(err)
	}
	in.FactRevision = fc.FactRevision
	_, err = svc.MatchFacts(ctx, uid, in)
	aiRequireCode(t, err, 409)
	_, err = svc.VerifyFacts(ctx, uid, in.BodyInput, &fc)
	aiRequireCode(t, err, 409)
	_, err = svc.VerifyReview(ctx, uid, key, in.PageType, in.Subject, factExcerpt(in.BodyInput), false)
	aiRequireCode(t, err, 409)
}
