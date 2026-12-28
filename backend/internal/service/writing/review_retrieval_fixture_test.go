//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  编辑稿复审检索的离线对照

package writing

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

type retrievalVersions []repository.VersionState

// 保留完整版本链，包括同范围的其他政策及撤回记录。
func (v retrievalVersions) ImpactVersions([]uint64) ([]repository.VersionState, error) {
	return v, nil
}

// MYGO_REVIEW_FIXTURE 指向受控的本地 JSON。只复测有历史检查项的文章，
// 不重放模型、不连接数据库、不记录正文。可选范围和空策划下补入的依据均不代表审核通过。
func TestWritingReviewRetrievalFixture(t *testing.T) {
	path := os.Getenv("MYGO_REVIEW_FIXTURE")
	if path == "" {
		t.Skip("未提供离线审核样本")
	}
	var sample struct {
		Pages []struct {
			ID                 uint64
			Title, Body, Scene string
			Checks             []dto.WritingCheck
			Blocks             []dto.WritingBlock
		}
		Versions retrievalVersions
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := json.NewDecoder(file).Decode(&sample); err != nil {
		t.Fatal(err)
	}
	today := evidence.Day(time.Now())
	var pages, historical, offered, total, missed, extra, automatic, proofs, overflow int
	for _, p := range sample.Pages {
		if len(p.Checks) == 0 {
			continue
		}
		blocks := p.Blocks
		if len(blocks) == 0 {
			// 只为政策检索提供词项，HTML 的脱敏和改稿完整性由 correction 专测。
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(p.Body))
			if err != nil {
				t.Fatal(err)
			}
			doc.Find("script, style, template, iframe, noscript, [hidden], [aria-hidden=true]").Remove()
			doc.Find("p, li, h1, h2, h3, h4, h5, h6, br, td, th, tr").AfterHtml("\n")
			blocks = []dto.WritingBlock{{ID: "B1", Kind: "paragraph", Text: originalCopyText(doc.Text())}}
		} else {
			historical++
			t.Logf("#%d 使用历史分段", p.ID)
		}
		title, ok := MaskArticleText(p.Title)
		parts := [][]dto.WritingBlock{blocks}
		if !ok || writingText(parts) == "" {
			t.Errorf("#%d 无可复测的原文分段", p.ID)
			continue
		}
		pages++
		w := writingWork{original: parts, in: dto.WritingInput{Mode: "review", Scene: p.Scene, Subject: title, PageID: p.ID, PartCount: len(parts)}}
		w.indexWritingVersions(sample.Versions, today)
		s := w.searchWritingScopes(w.scopes, false)
		w.lookup = &s
		rows, opts := s.referenceOptions(w.article())
		if len(rows) > writingCatalogueLimit || len(opts) > 2*writingCatalogueLimit {
			t.Errorf("#%d 候选超过上限", p.ID)
		}
		if len(rows) > 0 {
			offered++
		}
		if s.overLimit {
			overflow++
		}
		total += len(opts)
		missed += len(s.allowed) - len(opts)
		extra += len(s.catalogue) - len(rows)
		var ids, loaded []uint64
		for _, opt := range opts {
			ids = append(ids, opt.Key)
		}
		got, _, err := w.resolveReviewPlan(sample.Versions)
		if err != nil {
			t.Errorf("#%d 离线复核候选版本失败", p.ID)
			continue
		}
		for _, proof := range got {
			loaded = append(loaded, proof.ref.Key)
		}
		if len(got) != 0 {
			automatic++
		}
		proofs += len(got)
		t.Logf("#%d indexed=%d catalogue=%d allowed=%d options=%v auto=%v overflow=%t", p.ID, len(w.scopes), len(s.catalogue), len(s.allowed), ids, loaded, s.overLimit)
	}
	if pages == 0 || len(sample.Versions) == 0 {
		t.Fatal("离线样本中缺少检查项或版本")
	}
	t.Logf("date=%s pages=%d historicalBlocks=%d withOptions=%d options=%d omitted=%d ineligible=%d withProofs=%d proofs=%d overflow=%d", today, pages, historical, offered, total, missed, extra, automatic, proofs, overflow)
}
