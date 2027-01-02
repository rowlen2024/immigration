package policyfetch

import "testing"

func TestRejectShell(t *testing.T) {
	for _, s := range []string{
		"<form><label>姓名</label><input value='名字'><button>查询</button></form>",
		"<main><form><input type=password>账号登录验证</form></main>",
		"<h1>Loading...</h1>",
		"<title>Maintenance</title><p>Temporary maintenance. Come back tomorrow.</p>",
		"<title>登录 - 申请系统</title><p>请提供身份</p>",
		"<meta http-equiv='refresh' content='0;url=https://www.gov.hk/'><p>稍后</p>",
		"<main>To use this website please enable JavaScript.</main>",
		"<p style='visibility:hidden'>不要采集</p><div aria-hidden=true>不要采集</div>",
		"<iframe src='x'>Stream</iframe><script>document.write('text')</script>",
	} {
		d, e := htmlDocument([]byte(s))
		if e == nil || d != "" {
			t.Errorf("接纳了空壳或受限页 %s", s)
		}
	}
}
