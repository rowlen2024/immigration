//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  咨询邮件与意向项目查询的测试替身
//
//  Date: 2026-12-23
//  Author: mixlinker

// Package testmail 为咨询通知与网站设置集成测试提供邮件和项目查询替身。
package testmail

import (
	"testing"

	"mygo-immigration/backend/internal/model"
)

// MailerFunc 将邮件发送测试逻辑适配为通知器依赖。
type MailerFunc func(to, subject, body string) error

// SendHTML 将 HTML 邮件参数原样交给测试逻辑。
func (f MailerFunc) SendHTML(to, subject, body string) error {
	return f(to, subject, body)
}

// ProjectReaderFunc 将轻量项目查询测试逻辑适配为必需依赖。
type ProjectReaderFunc func(slugs []string) ([]model.Project, error)

// FindBySlugsLight 将原始 slug 交给测试逻辑。
func (f ProjectReaderFunc) FindBySlugsLight(slugs []string) ([]model.Project, error) {
	return f(slugs)
}

// UnexpectedProjects 为不应查询项目的场景提供必需依赖。
func UnexpectedProjects(t *testing.T) ProjectReaderFunc {
	t.Helper()
	return func([]string) ([]model.Project, error) {
		t.Error("当前通知场景不应查询项目")
		return nil, nil
	}
}
