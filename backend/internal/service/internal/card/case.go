//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  首页和项目共用的案例卡片
//
//  Date: 2026-12-23
//  Author: mixlinker

package card

import (
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/media"
)

// CasePreview 展示案例标识、路径、名称、来源地及公开照片。
func CasePreview(c *model.Case) dto.CasePreview {
	return dto.CasePreview{
		ID:            c.ID,
		Slug:          c.Slug,
		Name:          c.Name,
		CountryFrom:   c.CountryFrom,
		PhotoURL:      c.PhotoURL,
		PhotoVariants: media.ResolveImageVariants(c.PhotoURL, media.UploadContextCase),
	}
}

// ProjectCases 组装项目详情中的关联案例卡片。
func ProjectCases(cases []model.Case) []dto.ProjectCaseCard {
	cards := make([]dto.ProjectCaseCard, len(cases))
	for i := range cases {
		c := &cases[i]
		cards[i] = dto.ProjectCaseCard{
			CasePreview:      CasePreview(c),
			Summary:          CaseSummary(c.Content),
			InvestmentAmount: c.InvestmentAmount,
			ProcessingPeriod: c.ProcessingPeriod,
		}
	}
	return cards
}

// CaseSummary 用分词器提取案例预览文本，达到展示长度即停止。
func CaseSummary(content string) string {
	z := html.NewTokenizer(strings.NewReader(content))
	const limit = repository.CaseSummaryLength
	text := make([]rune, 0, limit+1)
	space, hidden := false, false
	for {
		switch token := z.Next(); token {
		case html.ErrorToken:
			return string(text)
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "style", "script", "iframe":
				hidden = token == html.StartTagToken
			case "p", "br", "div", "li", "tr", "td", "th", "h1", "h2", "h3", "h4", "h5", "h6":
				space = true
			}
		case html.TextToken:
			if hidden {
				continue
			}
			for _, r := range string(z.Text()) {
				if unicode.IsSpace(r) {
					space = true
					continue
				}
				if space && len(text) > 0 {
					text = append(text, ' ')
				}
				space = false
				text = append(text, r)
				if len(text) >= limit {
					return strings.TrimSpace(string(text[:limit]))
				}
			}
		}
	}
}
