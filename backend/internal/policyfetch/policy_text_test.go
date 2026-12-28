package policyfetch

import (
	"fmt"
	"strings"
	"testing"
)

func TestStablePolicyText(t *testing.T) {
	const calendar = "Calendar 2026\nNovember 2026\nS\nM\nT\nW\nT\nF\nS\n1\t2\t3\t4\t5\t6\t7\n8\t9\t10\t11\t12\t13\t14\n15\t16\t17\t18\t19\t20\t21\n22\t23\t24\t25\t26\t27\t28\n29\t30"
	makeDoc := func(news, day, views string) string {
		return fmt.Sprintf("Close Menu\nRECENT NEWS\n%s\nFacebook\nInstagram\nYouTube\nTikTok\n%s\nFacebook\nYouTube\nInstagram\nWhatsApp\nTrending\n%s\nEvent A\nEvent B\nEvent C\nEvent D\nApplication procedure\nNovember 26, 2026Updated:November 26, 20263 Mins Read%s Views\nShare\nApplications close on May 31.\nExceptions apply.\n%s\nImportant notice", news, day, news, views, calendar)
	}
	a := makeDoc("Budget\nArts\nGames\nMuseums", "Monday, December 21", "3,710")
	b := makeDoc("Culture\nEducation\nNews\nTransport", "Thursday, December 24", "3,753")
	expected := "Application procedure\nNovember 26, 2026Updated:November 26, 20263 Mins Read\nShare\nApplications close on May 31.\nExceptions apply.\nImportant notice"
	if PolicyText(a) != expected || PolicyText(b) != expected || PolicyText(expected) != expected {
		t.Fatalf("正文提取不稳定 %q", PolicyText(a))
	}
	for _, pair := range [][2]string{{"31.", "30."}, {"Updated:November 26", "Updated:November 28"}, {"Exceptions apply.", "No exceptions."}, {"Important notice", "Important notice: programme ended"}, {"29\t30", "29\t30\tDeadline"}, {"Trending", "Notice"}, {"procedure", "update"}} {
		if PolicyText(strings.Replace(b, pair[0], pair[1], 1)) == expected {
			t.Fatal("漏掉实质变化", pair)
		}
	}
	pdf := "【第 1 页】\n" + a
	if PolicyText(pdf) != pdf {
		t.Fatal("不得重排 PDF")
	}
}

func TestPolicyWidgetsKeepWarningsAndLinks(t *testing.T) {
	raw := `<main><article><h1>本期费用</h1><p>成人 1000 元</p><span class="post-views">125 views</span>
 <span class="view-count">申请费用 123 元</span><aside role="alert">新规将于 2027 年实施</aside></article></main>
 <aside><section class="widget_recent_entries"><h2>最近新闻</h2><ul><li><a href="/next">新闻标题</a></li></ul></section>
 <section class="widget_recent_posts"><h2>请阅读</h2><a href="/other">最新通知</a><p>限期变更</p></section>
 <section class="widget_recent_entries" role="alert"><ul><li><a href="/notice">暂停申请</a></li></ul></section>
 <table><tr><td>年龄</td><td>25</td></tr></table></aside>`
	doc, err := Parse(t.Context(), "https://river.gov/original", "text/html", []byte(raw))
	if err != nil || strings.Contains(doc.Text, "125 views") || strings.Contains(doc.Text, "新闻标题") || len(doc.Links) != 3 {
		t.Fatal(doc, err)
	}
	for _, v := range []string{"1000 元", "申请费用 123 元", "新规将于", "暂停申请", "限期变更", "年龄\t25"} {
		if !strings.Contains(doc.Text, v) {
			t.Fatal("丢失条款", v, doc.Text)
		}
	}
}
