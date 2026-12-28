package policy

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/model"
	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/service/internal/automationtest"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/maintenance"
	"mygo-immigration/backend/internal/service/policy/source"
)

func readerPage(views string) string {
	return "公告\nNovember 26, 20262 Mins Read" + views + " Views\nShare\n合成测试短引\n未成年人除外。"
}

func TestReadingCountDoesNotInvalidateEvidence(t *testing.T) {
	now := time.Now()
	row := model.PolicySource{ID: 1, IntervalHours: 168}
	source.RecordCheck(&row, 1, now, readerPage("280"), nil)
	// 模拟旧采集器保存的整页摘要。升级后同一正文继续使用已经核准的身份。
	row.Digest = fmt.Sprintf("%x", sha256.Sum256([]byte(row.Material)))
	row.ConfirmedAt, row.ConfirmedDigest, row.ConfirmedMaterial = &now, row.Digest, row.Material
	after := readerPage("293")
	e := source.RecordCheck(&row, 0, now, after, nil)
	if e.Status != "unchanged" || !source.Confirmed(row) || row.Material != after || row.ChangedAt != nil {
		t.Fatal(e, row)
	}
	e = source.RecordCheck(&row, 0, now, strings.Replace(after, "除外", "也适用", 1), nil)
	if e.Status != "changed" || !strings.Contains(e.Difference, "也适用") || strings.Contains(e.Difference, "Views") {
		t.Fatal(e)
	}
}

func TestLegacyBlockedDocumentsMySQL(t *testing.T) {
	for _, mode := range []string{"noise", "scope", "unknown-baseline", "missing"} {
		t.Run(mode, func(t *testing.T) {
			r, now := automationtest.Repo(t)
			s := New(r)
			ctx := t.Context()
			before := now.Add(-2 * time.Hour)
			d := examplePolicy()
			d.Sources = append(d.Sources, d.Sources[0])
			hash := sha256.New()
			for i, suffix := range []string{"", "news/second/"} {
				d.Sources[i].URL += suffix
				prior, current := readerPage("280"), readerPage("293")
				if i == 1 {
					switch mode {
					case "scope":
						current = strings.Replace(current, "除外", "也适用", 1)
					case "missing":
						current = strings.Replace(current, "合成测试短引", "条款已删除", 1)
					}
				}
				row := automationtest.AddSource(t, r, now, suffix, current, false)
				row.Digest = fmt.Sprintf("%x", sha256.Sum256([]byte(current)))
				row.ConfirmedDigest = fmt.Sprintf("%x", sha256.Sum256([]byte(prior)))
				row.ConfirmedMaterial, row.ConfirmedAt = prior, &before
				row.Status, row.Difference, row.ChangedAt = "changed", "旧版整页差异", row.CheckedAt
				row.Revision++
				ok, err := r.UpdateSource(&row, "digest", "confirmed_digest", "confirmed_material", "confirmed_at", "status", "difference", "changed_at")
				if err != nil || !ok {
					t.Fatal(err)
				}
				fmt.Fprintf(hash, "%d:%s:%s\n", row.ID, row.URL, row.ConfirmedDigest)
			}
			d.CheckedAt, d.ReviewDueAt = evidence.Day(before), policyWindow(now, 28)
			head := model.Policy{PolicyKey: "legacy-noise", State: "published", CurrentVersion: 1, BaseVersion: 1, DraftRevision: 1, OwnerID: 8, UpdatedAt: before}
			indexPolicy(&head, &d)
			if err := r.Save(&head); err != nil {
				t.Fatal(err)
			}
			v := model.PolicyVersion{PolicyID: head.ID, Version: 1, Jurisdiction: d.Jurisdiction, Program: d.Program, Topic: d.Topic, SubjectType: d.SubjectType,
				EventType: d.EventType, ValidFrom: d.ValidFrom, ReviewDueAt: d.ReviewDueAt, Snapshot: d, EditorID: 8, ReviewerID: 9, PublishedAt: before}
			if err := r.Publish(&v); err != nil {
				t.Fatal(err)
			}
			m := model.PolicyMaintenance{PolicyID: head.ID, Version: 1, Fingerprint: fmt.Sprintf("%x", hash.Sum(nil)), VerifiedAt: &before, CheckedOn: d.CheckedAt, ReviewDueAt: d.ReviewDueAt, Blocked: true, PolicyRun: model.PolicyRun{Status: "retrying", Attempts: 2}}
			if mode == "unknown-baseline" {
				m.Fingerprint = strings.Repeat("f", 64)
			}
			if err := r.SaveMaintenance(&m); err != nil {
				t.Fatal(err)
			}
			calls := 0
			err := s.maintenance.MaintainOne(ctx, now, func(context.Context, maintenance.Authorization, *domain.Rule, []maintenance.Material, string) (maintenance.Decision, error) {
				calls++
				return maintenance.Decision{}, context.DeadlineExceeded
			})
			if err != nil {
				t.Fatal(err)
			}
			after, err := r.KnowledgeVersion(head.ID, 1)
			if err != nil || after.CurrentVersion != 1 {
				t.Fatal(err)
			}
			if mode == "noise" {
				events, err := r.Events(head.ID, 1)
				if err != nil || len(events) != 1 || events[0].Action != "auto_verify" || calls != 0 || after.Blocked || after.Maintenance.Status != "normal" {
					t.Fatal("未恢复误暂停", err, events, calls, after.Maintenance)
				}
			} else if calls != 1 || !after.Blocked || after.Maintenance.Status != "retrying" || after.Maintenance.Attempts != 0 {
				t.Fatal("不得自动解除真实或无法证明的变化", calls, after.Maintenance)
			}
		})
	}
}

func TestPolicyAutomaticTerminationMySQL(t *testing.T) {
	r, now := automationtest.Repo(t)
	s := New(r)
	ctx := t.Context()
	row := automationtest.AddSource(t, r, now, "", "合成测试短引", false)
	rule := examplePolicy()
	if err := s.maintenance.IntakeOne(ctx, now, func(context.Context, maintenance.Authorization, *domain.Rule, []maintenance.Material, string) (maintenance.Decision, error) {
		return maintenance.Decision{Action: "create", Rule: rule}, nil
	}); err != nil {
		t.Fatal(err)
	}
	board, err := s.Knowledge(ctx, "normal", 1, 20)
	if err != nil || len(board.Items) != 1 {
		t.Fatal(board, err)
	}
	id := board.Items[0].PolicyID
	day := evidence.Day(now)
	clause := "进修受养人就业条件自" + day + "起废止。"
	row, err = r.Source(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.checkSource(ctx, 9, row.ID, row.Revision, func(context.Context, string) (string, error) { return clause, nil }); err != nil {
		t.Fatal(err)
	}
	if err = s.maintenance.MaintainOne(ctx, time.Now(), func(_ context.Context, _ maintenance.Authorization, old *domain.Rule, _ []maintenance.Material, _ string) (maintenance.Decision, error) {
		d := *old
		d.ValidUntil = day
		d.Sources = append([]domain.Source(nil), old.Sources...)
		d.Sources[0].Quote = clause
		return maintenance.Decision{Action: "retire", Rule: d}, nil
	}); err != nil {
		t.Fatal(err)
	}
	v, err := r.Version(id, 1)
	if err != nil || !v.Withdrawn || v.Snapshot.Sources[0].Quote != rule.Sources[0].Quote {
		t.Fatal(v, err)
	}
	events, err := r.Events(id, 1)
	if err != nil || len(events) == 0 || events[0].ActorID != 0 || events[0].Action != "withdraw" || !strings.Contains(events[0].Reason, clause) {
		t.Fatal(events, err)
	}
}
