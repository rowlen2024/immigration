//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  页面与案例的富文本只读展示测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package integration

import (
	"mygo-immigration/backend/internal/service/cases"
	"mygo-immigration/backend/internal/service/page"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/internal/testfixture"
	"mygo-immigration/backend/internal/service/internal/testimage"
	"mygo-immigration/backend/internal/servicetest"
)

func TestRichImagesOnlyInDisplayResponses(t *testing.T) {
	testimage.Prepare(t, "photo.png", 80, 120)
	const content = `<img src="/uploads/photo.png" alt="申请材料">`
	article := &model.Page{Content: content}
	findPage := func(string) (*model.Page, error) { return article, nil }
	dry := servicetest.DryRun(t)
	svc := page.New(&testfixture.PageRepo{
		FindBySlugFn:          findPage,
		FindBySlugPublishedFn: findPage,
	}, testfixture.NavigationRepo{}, dry.PublicVersion)
	detail, err := svc.GetBySlug("test")
	if err != nil || !strings.Contains(detail.Content, `width="80" height="120"`) || article.Content != content {
		t.Fatalf("公开详情图片处理异常，详情 %+v，原文 %q，错误 %v", detail, article.Content, err)
	}
	preview, err := svc.GetBySlugPreview("test")
	if err != nil || preview.Content != detail.Content || article.Content != content {
		t.Fatalf("预览图片处理异常，预览 %+v，原文 %q，错误 %v", preview, article.Content, err)
	}
	c := &model.Case{Content: content}
	home := homepage.New(&testfixture.HomeConfigRepo{}, &testfixture.ProjectRepo{}, &testfixture.CaseRepo{}, &testfixture.TestimonialRepo{}, testfixture.HomeVersions{})
	cs := cases.New(&testfixture.CaseRepo{FindBySlugFn: func(string) (*model.Case, error) { return c, nil }}, home, dry.PublicVersion)
	got, err := cs.GetBySlug("test")
	if err != nil || !strings.Contains(got.Content, `width="80" height="120"`) || c.Content != content {
		t.Fatalf("case detail: %+v, source: %q, err: %v", got, c.Content, err)
	}
}
