package service

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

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
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("policy seeds: %v", err)
	}
	var all []dto.PolicyCreate
	seen := map[string]bool{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		var rows []dto.PolicyCreate
		if err := dec.Decode(&rows); err != nil || len(rows) == 0 || dec.Decode(new(any)) != io.EOF {
			t.Fatalf("%s: %v", file, err)
		}
		for _, row := range rows {
			r := row.Draft
			if r == nil || seen[row.Key] || !policyKeyPattern.MatchString(row.Key) {
				t.Fatalf("missing, duplicate or invalid key: %s", row.Key)
			}
			seen[row.Key] = true
			if err := validatePolicy(r, true, r.CheckedAt); err != nil {
				t.Errorf("%s: %v", row.Key, err)
			}
			if utf8.RuneCountInString(r.Conclusion) > 300 || !strings.Contains(r.Conclusion, r.Conditions) || r.Exceptions != "无" && !strings.Contains(r.Conclusion, r.Exceptions) {
				t.Errorf("%s: unsafe abbreviated conclusion", row.Key)
			}
			for _, prev := range all {
				other := prev.Draft
				if policyScopeIndex(other.Scope) == policyScopeIndex(r.Scope) && (other.ValidUntil == "" || other.ValidUntil > r.ValidFrom) && (r.ValidUntil == "" || r.ValidUntil > other.ValidFrom) {
					t.Errorf("overlapping rules: %s, %s", prev.Key, row.Key)
				}
			}
			all = append(all, row)
		}
	}
	if t.Failed() {
		t.FailNow()
	}
	return all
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
