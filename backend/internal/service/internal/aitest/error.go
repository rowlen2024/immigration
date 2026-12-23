//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  模型与政策服务业务错误码断言
//
//  Date: 2026-12-23
//  Author: mixlinker

package aitest

import (
	"errors"
	"testing"

	"mygo-immigration/backend/internal/service/ai"
)

// RequireCode 验证返回的业务错误类型和对外状态码。
func RequireCode(t *testing.T, err error, code int) {
	t.Helper()
	var e *ai.Error
	if !errors.As(err, &e) || e.Code != code {
		t.Fatalf("expected %d, got %v", code, err)
	}
}
