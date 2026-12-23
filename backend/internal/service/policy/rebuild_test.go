//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策重建清单及快照完整性验证
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

func TestPolicyRebuildManifest(t *testing.T) {
	rows := readPolicySeeds(t)
	dir := t.TempDir()
	raw, err := json.MarshalIndent(rows[:1], "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "partial.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := PreparePolicyRebuild(path, ""); err == nil {
		t.Fatal("部分导出不能替换整库")
	}
	a := rows[0]
	b := a
	b.Key += "-copy"
	for _, bad := range [][]dto.PolicyCreate{nil, {{Key: "invalid"}}, {a, a}, {a, b}} {
		if evidence.ValidateManifest(bad, "") == nil {
			t.Fatalf("无效清单被接受 %v", bad)
		}
	}
	if evidence.ValidateManifest(rows, a.Draft.ReviewDueAt) == nil {
		t.Fatal("过期待核资料不能重新发布")
	}
	for _, row := range rows {
		for _, s := range row.Draft.Sources {
			if policyfetch.ResourceURL(s.URL) == "" {
				t.Fatal("无规范资源地址", row.Key)
			}
		}
	}
}

func TestPolicyRebuildSnapshots(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	const raw = "https://www.immd.gov.hk/pdforms/test.pdf"
	ref := domain.Source{
		URL:   raw + "#page=2",
		Quote: "需提交申请",
	}
	refs := map[string][]domain.Source{raw: {ref}}
	makeDoc := func(first, second string) policySeedSnapshot {
		body := "【第 1 页】\n" + first + "\n【第 2 页】\n" + second
		return policySeedSnapshot{
			URL:         ref.URL,
			ResourceURL: raw,
			Status:      200,
			Text:        body,
			Pages:       []string{first, second},
			Digest:      fmt.Sprintf("%x", sha256.Sum256([]byte(body))),
			FetchedAt:   now,
		}
	}
	doc := makeDoc("申请指南", "申请人需提交申请及证明材料。")
	path := filepath.Join(t.TempDir(), "snapshots.jsonl")
	read := func(docs ...policySeedSnapshot) (map[string]policySeedSnapshot, error) {
		var b strings.Builder
		enc := json.NewEncoder(&b)
		for _, doc := range docs {
			if err := enc.Encode(doc); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(path, []byte(b.String()), 0600); err != nil {
			t.Fatal(err)
		}
		return readPolicySnapshots(path, refs, now, io.Discard)
	}
	if rows, err := read(doc, doc); err != nil || len(rows) != 1 || !rows[raw].confirmed {
		t.Fatal(err, "重复采集或有效原文未识别")
	}
	ambiguous := makeDoc(ref.Quote, ref.Quote)
	if rows, err := read(ambiguous); err != nil || len(rows) != 1 || rows[raw].confirmed {
		t.Fatal(err, "重复引文不能确认基线")
	}
	if _, err := read(doc, ambiguous); err == nil {
		t.Fatal("拒绝同文件多版本")
	}
	if _, err := read(makeDoc(ref.Quote, "无关文字")); err == nil {
		t.Fatal("禁止使用其他页的证据")
	}
	if _, err := read(makeDoc("题名", "无关文字")); err == nil {
		t.Fatal("缺少引文")
	}
	for name, change := range map[string]func(*policySeedSnapshot){
		"stale":        func(d *policySeedSnapshot) { d.FetchedAt = now.Add(-25 * time.Hour) },
		"future":       func(d *policySeedSnapshot) { d.FetchedAt = now.Add(time.Second) },
		"failed":       func(d *policySeedSnapshot) { d.Error = "不完整" },
		"not-modified": func(d *policySeedSnapshot) { d.Status = 304 },
		"digest":       func(d *policySeedSnapshot) { d.Text += "篡改" },
		"pages":        func(d *policySeedSnapshot) { d.Pages = []string{"错页", ref.Quote} },
		"no-pages":     func(d *policySeedSnapshot) { d.Pages = nil },
		"address":      func(d *policySeedSnapshot) { d.URL = "https://www.immd.gov.hk/other" },
	} {
		altered := doc
		change(&altered)
		if _, err := read(altered); err == nil {
			t.Errorf("%s 快照不能作为基线", name)
		}
	}
}
