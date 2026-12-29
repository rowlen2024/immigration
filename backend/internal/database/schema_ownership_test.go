//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  检查应用和测试是否绕过 SQL 迁移管理数据库结构
//
//  Date: 2026-12-29
//  Author: mixlinker

package database

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// TestSQLMigrationOwnership 检查 Go 语法树，防止应用或测试重新引入模型自动迁移和索引声明。
func TestSQLMigrationOwnership(t *testing.T) {
	files := token.NewFileSet()
	for _, dir := range []string{"cmd", "database", "internal"} {
		// inspect 仅检查 Go 源码，不把注释和历史迁移脚本中的说明当成调用。
		inspect := func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || filepath.Ext(path) != ".go" {
				return err
			}
			file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			// 检查标识符也能发现先赋给变量、再间接调用的方法。
			for node := range ast.Preorder(file) {
				switch item := node.(type) {
				case *ast.Ident:
					if item.Name == "AutoMigrate" {
						t.Errorf("%s 禁止模型自动迁移，请使用 SQL 迁移文件", files.Position(item.Pos()))
					}
				case *ast.Field:
					if item.Tag == nil {
						continue
					}
					tag, err := strconv.Unquote(item.Tag.Value)
					if err != nil {
						return err
					}
					for _, option := range strings.Split(reflect.StructTag(tag).Get("gorm"), ";") {
						key, _, _ := strings.Cut(option, ":")
						switch strings.ToLower(key) {
						case "index", "uniqueindex", "unique", "constraint":
							t.Errorf("%s 索引和约束由 SQL 维护，请移除 %q", files.Position(item.Pos()), option)
						}
					}
				}
			}
			return nil
		}
		if err := filepath.WalkDir(filepath.Join("..", "..", dir), inspect); err != nil {
			t.Fatal(err)
		}
	}
}
