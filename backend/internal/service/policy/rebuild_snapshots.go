//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  重建知识库所需的采集快照读取与引文核对
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

type policySeedSnapshot struct {
	URL         string    `json:"url"`
	ResourceURL string    `json:"resource_url"`
	Status      int       `json:"status"`
	Text        string    `json:"text"`
	Pages       []string  `json:"pages"`
	Error       string    `json:"error"`
	Digest      string    `json:"digest"`
	FetchedAt   time.Time `json:"fetched_at"`
	confirmed   bool
}

// 同一文件按物理页码复核每次引用。只要有一处短引重复，该文件就需另行确认。
// 错页、未命中或不完整时不能将该文件用作基线。
func checkPolicySnapshot(s *policySeedSnapshot, refs []domain.Source) bool {
	s.confirmed = true
	if len(s.Pages) > 0 {
		var b strings.Builder
		for i, page := range s.Pages {
			fmt.Fprintf(&b, "【第 %d 页】\n%s\n", i+1, page)
		}
		if strings.TrimSpace(b.String()) != s.Text {
			return false
		}
	}
	for _, ref := range refs {
		// 页码必须来自采集器给出的完整分页，不能仅凭正文中的同名段落判断。
		if len(s.Pages) == 0 && strings.Contains(ref.URL, "#page=") {
			return false
		}
		status, _ := evidence.SourceExcerpt(s.Text, ref)
		if status == "missing" {
			return false
		}
		if status != "ok" {
			s.confirmed = false
		}
	}
	return true
}

// 采集对照文件也可能包含失败请求和清单之外的地址，不能据此增加监测范围。
// 原始 JSONL 全文写入确认摘要，日志中不输出网页、诊断文本或外链。
func readPolicySnapshots(path string, refs map[string][]domain.Source, now time.Time, digest io.Writer) (map[string]policySeedSnapshot, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const limit = 128 << 20
	reader := &io.LimitedReader{
		R: f,
		N: limit + 1,
	}
	scan := bufio.NewScanner(io.TeeReader(reader, digest))
	scan.Buffer(make([]byte, 64<<10), 32<<20)
	result := map[string]policySeedSnapshot{}
	seen := map[string]string{}
	line := 0
	for scan.Scan() {
		line++
		var snap policySeedSnapshot
		if !utf8.Valid(scan.Bytes()) || json.Unmarshal(scan.Bytes(), &snap) != nil || snap.ResourceURL == "" || snap.URL == "" || policyfetch.ResourceURL(snap.URL) != snap.ResourceURL {
			return nil, fmt.Errorf("第 %d 行采集记录或来源地址无效", line)
		}
		raw := snap.ResourceURL
		if len(refs[raw]) == 0 || snap.Error != "" || snap.Status != 200 {
			continue
		}
		if !evidence.OfficialSource(snap.URL) || snap.FetchedAt.After(now) || now.Sub(snap.FetchedAt) > 24*time.Hour || strings.TrimSpace(snap.Text) == "" || len(snap.Text) > policyfetch.TextBytes || strings.ContainsAny(snap.Text, "\x00\uFFFD") ||
			fmt.Sprintf("%x", sha256.Sum256([]byte(snap.Text))) != snap.Digest {
			return nil, fmt.Errorf("第 %d 行成功快照的时间、正文或摘要不合格", line)
		}
		if prev, ok := seen[raw]; ok && prev != snap.Digest {
			return nil, fmt.Errorf("第 %d 行同一资源存在不同的采集版本", line)
		}
		seen[raw] = snap.Digest
		if !checkPolicySnapshot(&snap, refs[raw]) {
			delete(result, raw)
			continue
		}
		snap.Pages = nil
		result[raw] = snap
	}
	if err := scan.Err(); err != nil {
		return nil, err
	}
	if reader.N == 0 || len(result) == 0 {
		return nil, errors.New("快照超过 128 MiB 或没有可核对的完整原文")
	}
	return result, nil
}
