package policy

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/model"
	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/internal/automationtest"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/maintenance"
)

func TestDiscoveryItemsMySQL(t *testing.T) {
	r, now := automationtest.Repo(t)
	s, ctx := New(r), t.Context()
	first := strings.NewReplacer("2031-02-01", "2020-01-01", "2030-12-01", "2020-01-01", "2032-01-01", "").Replace(policytest.OfficialCreate)
	second := strings.NewReplacer("报名费", "资料费", "1,200", "2,000", "首次报名", "首次领取资料").Replace(first)
	third := strings.NewReplacer("报名费", "证件费", "1,200", "3,000", "首次报名", "首次领证").Replace(first)
	text := "2020年1月1日发布，同时生效。\n收费范围\n" + policytest.OfficialQuote + "\n首次领取资料每人 2,000 元，补报名免收。"
	row := automationtest.AddSource(t, r, now, "news/fees.html", text, false)
	calls := 0
	items := func(list ...string) string { return "{\"items\":[" + strings.Join(list, ",") + "]}" }
	extract := items(first, second)
	assess := func(_ context.Context, cfg maintenance.Authorization, prior *domain.Rule, docs []maintenance.Material, today string) (maintenance.Decision, error) {
		if prior != nil {
			t.Fatal("同一文件不应触发跨文件替代")
		}
		return cfg.Evaluate(prior, docs, today, func(system, user string, parse func(string) (string, error)) error {
			calls++
			if calls == 3 {
				return ai.ErrRateLimited
			}
			answer := strings.Replace(policytest.OfficialVerify, "bounded", "ongoing", 1)
			if system == maintenance.ExtractInstruction {
				if calls == 4 {
					t.Fatal("进度恢复时重复提取")
				}
				if calls >= 5 && !strings.Contains(user, "\"existing\":[{") {
					t.Fatal("未提供同一文件的现有事项")
				}
				answer = extract
			}
			_, err := parse(answer)
			return err
		})
	}
	invoke := func(at time.Time) {
		t.Helper()
		if err := s.maintenance.IntakeOne(ctx, at, assess); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want int, state string, budget int) {
		t.Helper()
		rows, err := r.DiscoveryPolicies(row.URL, evidence.Day(now))
		if err != nil || len(rows) != want || calls != budget {
			t.Fatalf("事项 %d/%d，调用 %d/%d，错误 %v", len(rows), want, calls, budget, err)
		}
		run, err := r.Intake(row.ID)
		if err != nil || run.Status != state || run.Attempts != 0 || (run.DiscoveryQueue != nil) != (state == "retrying") {
			t.Fatal(run, err)
		}
		for _, v := range rows {
			if v.Version != 1 || v.Snapshot.Title == "" {
				t.Fatal("重复版本或缺少原文", v)
			}
		}
	}
	invoke(now)
	check(1, "retrying", 3)
	invoke(now.Add(2 * time.Hour))
	check(2, "published", 4)
	invoke(now.Add(3 * time.Hour))
	check(2, "published", 4)

	// 切换为普通来源。出现同页新事项后仅排队一次，不自动更改长期配置。
	src, err := r.Source(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	src.Intake = false
	src.Revision++
	if ok, err := r.UpdateSource(&src, "intake"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, err = s.checkSource(ctx, 1, src.ID, src.Revision, func(context.Context, string) (string, error) {
		return text + "\n首次领证每人 3,000 元，补报名免收。", nil
	}); err != nil {
		t.Fatal(err)
	}
	src, err = r.Source(src.ID)
	if err != nil || src.Intake {
		t.Fatal("临时分析改变长期配置", err)
	}
	queued, err := r.Intake(src.ID)
	if err != nil || queued.QueuedRevision != src.Revision || queued.Status != "waiting" {
		t.Fatal(queued, err)
	}
	extract = items(first, third)
	invoke(now.Add(3 * time.Hour))
	check(3, "published", 7)
	invoke(now.Add(4 * time.Hour))
	check(3, "published", 7)
}

func TestDiscoveryQueueRevocationMySQL(t *testing.T) {
	r, now := automationtest.Repo(t)
	row := automationtest.AddSource(t, r, now, "news/one.html", "合成测试短引", false)
	row.Intake = false
	row.Revision++
	if ok, err := r.UpdateSource(&row, "intake"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if err := r.QueueDiscovery(row.ID); err != nil {
		t.Fatal(err)
	}
	if id, err := r.NextIntake(now); err != nil || id != row.ID {
		t.Fatal(id, err)
	}
	runs, err := r.IntakeRuns([]model.PolicySource{row})
	if err != nil || runs[row.ID].Status != "waiting" {
		t.Fatal(runs, err)
	}
	run, err := r.Intake(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	run.LeaseToken = "in-flight"
	run.NextAttemptAt = maintenance.NextAttempt(now, time.Hour)
	if err = r.SaveIntake(&run); err != nil {
		t.Fatal(err)
	}
	if err = r.QueueDiscovery(row.ID); err != nil {
		t.Fatal(err)
	}
	if after, err := r.Intake(row.ID); err != nil || after.LeaseToken != run.LeaseToken {
		t.Fatal("重复排队覆盖正在处理的任务", err)
	}
	row.Revision++
	if ok, err := r.UpdateSource(&row, "title"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if id, err := r.NextIntake(now.Add(2 * time.Hour)); err != nil || id != 0 {
		t.Fatal("单次授权失效后仍可领取", err, id)
	}
	if rows, err := r.IntakeRuns([]model.PolicySource{row}); err != nil || len(rows) > 0 {
		t.Fatal("失效任务仍显示为处理中", err, rows)
	}
}

func TestDiscoveryDraftAndParentGuardsMySQL(t *testing.T) {
	r, now := automationtest.Repo(t)
	s, ctx := New(r), t.Context()
	row := automationtest.AddSource(t, r, now, "", "合成测试短引", false)
	draft := examplePolicy()
	draft.Topic = "工作权"
	if err := r.Save(&model.Policy{PolicyKey: "discovery-draft", State: "draft", OwnerID: 8, DraftRevision: 1, Draft: &draft}); err != nil {
		t.Fatal(err)
	}
	if err := s.maintenance.IntakeOne(ctx, now, func(context.Context, maintenance.Authorization, *domain.Rule, []maintenance.Material, string) (maintenance.Decision, error) {
		rule := draft
		rule.Topic = "就业"
		return maintenance.Decision{Action: "create", Rule: rule}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if run, err := r.Intake(row.ID); err != nil || run.Status != "attention" {
		t.Fatal("同义范围的人工草稿未保留", run, err)
	}
	parent := automationtest.AddSource(t, r, now, "news/main.html", "正式公告目录", true)
	child := automationtest.AddSource(t, r, now, "news/child.html", "合成测试短引", false)
	child.ParentID = parent.ID
	child.Revision++
	if ok, err := r.UpdateSource(&child, "parent_id"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	err := s.maintenance.IntakeOne(ctx, now, func(context.Context, maintenance.Authorization, *domain.Rule, []maintenance.Material, string) (maintenance.Decision, error) {
		for _, on := range []bool{false, true} {
			parent.Enabled = on
			parent.Revision++
			if ok, err := r.UpdateSource(&parent, "enabled"); !ok || err != nil {
				t.Fatal(ok, err)
			}
		}
		return maintenance.Decision{Action: "irrelevant"}, nil
	})
	if !errors.Is(err, ai.ErrConflict) {
		t.Fatal("栏目撤销后恢复，仍接受在途任务", err)
	}
	if run, err := r.Intake(child.ID); err != nil || run.Status == "irrelevant" {
		t.Fatal(run, err)
	}
}

func TestDiscoveryRepeatedStatementMySQL(t *testing.T) {
	r, now := automationtest.Repo(t)
	s := New(r)
	for i, path := range []string{"news/initial.html", "news/reprint.html"} {
		row := automationtest.AddSource(t, r, now, path, "合成测试短引", false)
		if err := s.maintenance.IntakeOne(t.Context(), now, func(_ context.Context, _ maintenance.Authorization, old *domain.Rule, _ []maintenance.Material, _ string) (maintenance.Decision, error) {
			if old != nil {
				t.Fatal("相同事实不应触发替代判断")
			}
			d := examplePolicy()
			d.Sources[0].URL = row.URL
			return maintenance.Decision{Action: "create", Rule: d}, nil
		}); err != nil {
			t.Fatal(err)
		}
		run, err := r.Intake(row.ID)
		if err != nil || run.Status != []string{"published", "linked"}[i] {
			t.Fatal(run, err)
		}
	}
	if rows, err := replayKnowledge(r); err != nil || len(rows) != 1 || rows[0].Version != 1 {
		t.Fatal("重复建立政策", rows, err)
	}
}
