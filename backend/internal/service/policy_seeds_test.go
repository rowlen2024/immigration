package service

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

// 以资料快照的核验日校验结构。复核期限仍由实际导入和提交审核时的时钟控制。
func readPolicySeeds(t *testing.T) []dto.PolicyCreate {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "docs", "plans", "policy-seeds")
	if _, err := os.Stat(filepath.Join("..", "..", "..", "docs")); os.IsNotExist(err) {
		t.Skip("backend-only checkout")
	}
	rows, err := readPolicyManifest(filepath.Join(dir, "current.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestPolicySeedData(t *testing.T) {
	rows := readPolicySeeds(t)
	t.Logf("validated %d draft payloads", len(rows))
}

// 仅在一次性测试库内演练完整生命周期。事务回滚，不调用模型。
// 已到复核期限的快照只测试创建，不改动资料中的日期来绕过时效检查。
func TestPolicySeedWorkflowMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	svc := NewPolicyService(repository.New(tx).Policies)
	ctx := t.Context()
	today := policyDay(time.Now())
	rows := readPolicySeeds(t)
	const uid = uint64(67001)
	ids := make(map[string]uint64)
	var count int
	for _, item := range rows {
		r := item.Draft
		if r.CheckedAt > today {
			continue
		}
		d, err := svc.Create(ctx, uid, item)
		if err != nil || d.State != "draft" || d.Current != nil || d.Draft == nil {
			t.Fatalf("%s create %v", item.Key, err)
		}
		if _, err = svc.Create(ctx, uid, item); err == nil {
			t.Fatalf("duplicate key %s", item.Key)
		}
		aiRequireCode(t, err, 409)
		if r.ReviewDueAt <= today {
			continue
		}
		for _, op := range []string{"submit", "publish"} {
			d, err = svc.Edit(ctx, uid, d.ID, op, dto.PolicyEdit{BaseVersion: d.BaseVersion, DraftRevision: d.DraftRevision, Reviewed: op == "publish", Reason: "隔离库演练"})
			if err != nil {
				t.Fatalf("%s %s: %v", item.Key, op, err)
			}
		}
		if d.Current == nil || d.Current.Snapshot.Conclusion != r.Conclusion {
			t.Fatalf("wrong version: %s", item.Key)
		}
		ids[item.Key] = d.ID
		count++
	}
	// 使用完整的已审核集合，按明确的地区、事项、身份、事件与时点核对每条规则。
	for _, item := range rows {
		if ids[item.Key] == 0 {
			continue
		}
		r := item.Draft
		req := policy.MatchRequest{Scope: r.Scope, Scene: "body", Text: r.Jurisdiction + r.Program + " " + r.Example}
		if r.EventType != "当前" || r.ValidFrom > today || (r.ValidUntil != "" && r.ValidUntil <= today) {
			req.EventDate = r.ValidFrom
			req.Historical = req.EventDate < today
		}
		result, err := svc.Match(ctx, ids[item.Key], req)
		if err != nil || result.Status != "matched" || len(result.Checks) != 1 || result.Checks[0].Title != r.Title {
			t.Errorf("%s match: %s %v", item.Key, result.Reason, err)
		}
	}
	t.Logf("%d draft payloads, %d within review period", len(rows), count)
}
