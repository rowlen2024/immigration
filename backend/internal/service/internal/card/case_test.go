//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  案例摘要截取测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package card

import (
	"strings"
	"testing"
)

func TestCaseSummary(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"", ""},
		{"   <img src='ignore.jpg'><br>   ", ""},
		{"\t收获  2 < 3\n", "收获 2 < 3"},
		{"<p>一<b>家</b>&nbsp;&amp; &#x4e8c;</p><p>成功<br>获批</p>", "一家 & 二 成功 获批"},
		{"<script>ignore</script><style>ignore</style><i>ok</i>", "ok"},
		{"<p title='" + strings.Repeat("a", 1000) + "'>正文</p>", "正文"},
		{strings.Repeat("🎉", 81), strings.Repeat("🎉", 80)},
	} {
		if got := CaseSummary(tc.input); got != tc.want {
			t.Errorf("summary = %q, want %q", got, tc.want)
		}
	}
}
