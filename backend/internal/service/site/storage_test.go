//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  网站设置读取错误和版本冲突测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package site_test

import (
	"encoding/json"
	"errors"
	"testing"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/internal/testfixture"
	"mygo-immigration/backend/internal/service/site"
)

type failedSiteRead struct{ *testfixture.HomeConfigRepo }

// SiteSettings 模拟新表的读取故障。
func (*failedSiteRead) SiteSettings() (*model.SiteSettings, error) {
	return nil, errors.New("read failed")
}

func TestStage1SiteRead(t *testing.T) {
	repo := &failedSiteRead{&testfixture.HomeConfigRepo{Configs: map[string]json.RawMessage{}}}
	s := site.New(repo, testfixture.HomeVersions{})
	if v, err := s.GetSiteConfig(); err == nil || v != nil {
		t.Fatal("read failure returned settings")
	}
	if err := s.UpdateSiteConfig(site.DefaultConfig(), 42); err == nil || len(repo.Configs) > 0 {
		t.Fatal("read failure created settings")
	}
}

func TestStage1SiteConflict(t *testing.T) {
	repo := &testfixture.HomeConfigRepo{Configs: map[string]json.RawMessage{"site": json.RawMessage(`{"site_name":"initial"}`)}}
	s := site.New(repo, testfixture.HomeVersions{})
	a, err := s.GetSiteConfig()
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.GetSiteConfig()
	if err != nil {
		t.Fatal(err)
	}
	a.SiteName = "new"
	if err := s.UpdateSiteConfig(a, 41); err != nil {
		t.Fatal(err)
	}
	b.ContactEmail = "b@example.com"
	if err := s.UpdateSiteConfig(b, 42); !errors.Is(err, site.ErrConflict) {
		t.Fatal(err)
	}
	if v, err := s.GetSiteConfig(); err != nil || v.SiteName != "new" || v.ContactEmail != "" || v.Revision != 1 {
		t.Fatal("stale write", v, err)
	}
}
