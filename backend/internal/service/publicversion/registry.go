//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  公开版本注册与按最长前缀分派
//
//  Date: 2026-12-23
//  Author: mixlinker

package publicversion

import (
	"sort"
	"strings"

	"mygo-immigration/backend/internal/repository"
)

// Resolver 根据具体资源键计算当前公开版本。
type Resolver func(key string) (repository.PublicVersion, error)

// Registry 保存每种资源前缀对应的解析函数，在根服务初始化时一次性注册。
type Registry map[string]Resolver

// Registrar 由每个提供公开资源版本的业务服务实现。
type Registrar interface {
	// RegisterPublicVersions 向应用注册本模块的缓存版本键。
	RegisterPublicVersions(reg Registry)
}

// New 汇总本应用启用的公开版本来源。
func New(modules ...Registrar) Registry {
	reg := make(Registry)
	for _, module := range modules {
		module.RegisterPublicVersions(reg)
	}
	return reg
}

// Register 注册单个资源键前缀的解析逻辑。
func (r Registry) Register(prefix string, resolver Resolver) {
	if prefix == "" || resolver == nil {
		return
	}
	r[prefix] = resolver
}

// Resolve 优先匹配最长前缀，未登记的键不出现在响应中。
func (r Registry) Resolve(keys []string) (map[string]string, error) {
	result := make(map[string]string)
	prefixes := make([]string, 0, len(r))
	for prefix := range r {
		prefixes = append(prefixes, prefix)
	}
	sort.Slice(prefixes, func(i, j int) bool {
		return len(prefixes[i]) > len(prefixes[j])
	})

	for _, key := range keys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		for _, prefix := range prefixes {
			if strings.HasPrefix(key, prefix) {
				version, err := r[prefix](key)
				if err != nil {
					return nil, err
				}
				result[key] = version.String()
				break
			}
		}
	}
	return result, nil
}
