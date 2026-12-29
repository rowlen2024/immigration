//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  随二进制提供迁移登记表定义和只读结构检查
//
//  Date: 2026-12-29
//  Author: mixlinker

// Package database 保存迁移入口和专库测试共用的 SQL。
package database

import _ "embed"

// Bootstrap 只建立迁移登记表，在读取第一条登记之前执行。
//
//go:embed migrations/bootstrap.sql
var Bootstrap string

// CheckSchema 返回当前版本不符合契约的结构，不执行任何写入。
//
//go:embed migrations/schema.check.sql
var CheckSchema string
