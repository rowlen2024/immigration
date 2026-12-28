package policyfetch

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

var viewLabel = regexp.MustCompile("(?i)^(?:(?:views?|阅读量|浏览量)[:：]? ?[0-9][0-9,]*|[0-9][0-9,]* ?(?:views?|次浏览))$")
var viewNumber = regexp.MustCompile("^[0-9][0-9,]*$")

// 只处理具体的装饰组件。不能按 aside、header 或所有含 date 的类删除整块内容。
func removeDecorations(dom *goquery.Document) {
	const protected = "article,[role=alert],[role=dialog],[role=status],[class*=notice i],[class*=announcement i],.footnote"
	// 只有带独立文章主体的页面才可过滤新闻组件。栏目列表本身可能就是政策原文。
	if dom.Find("article,main,[role=main]").Length() == 0 {
		return
	}
	const news = ".widget_recent_entries,.widget_recent_posts,.wp-block-latest-posts,.news-ticker,.recent-news,.trending-news"
	dom.Find(news + ",.post-views,.post-views-count,.view-count,.views-count,.entry-views,.widget_calendar,.wp-block-calendar").Each(func(_ int, el *goquery.Selection) {
		if el.Is(protected) || el.ParentsFiltered("[role=alert],[role=dialog],[role=status],[class*=notice i],[class*=announcement i]").Length() > 0 || el.Find(protected).Length() > 0 {
			return
		}
		text := strings.Join(strings.Fields(el.Text()), " ")
		switch {
		case el.Is(news):
			const outer = "aside,footer,header,.sidebar"
			if el.ParentsFiltered("article").Length() != 0 || (!el.Is(outer) && el.ParentsFiltered(outer).Length() == 0) || el.Find("li a[href]").Length() == 0 {
				return
			}
			// 只忽略链接列表和组件标题，若夹有正文则不能整体忽略。
			copy := el.Clone()
			copy.Find("a[href],.widget-title,.post-date,h2,h3").Remove()
			if strings.TrimSpace(copy.Text()) != "" {
				return
			}
		case el.Is(".widget_calendar,.wp-block-calendar"):
			if el.ParentsFiltered("article").Length() != 0 || el.Find("table").Length() != 1 || el.Find("thead th").Length() != 7 {
				return
			}
			n := 0
			valid := true
			el.Find("tbody td").Each(func(_ int, c *goquery.Selection) {
				v := strings.TrimSpace(c.Text())
				if v != "" {
					n++
					if v != strconv.Itoa(n) {
						valid = false
					}
				}
			})
			if !valid || n < 28 || n > 31 {
				return
			}
			copy := el.Clone()
			copy.Find("caption,thead,tbody,.wp-calendar-nav,.widget-title").Remove()
			if strings.TrimSpace(copy.Text()) != "" {
				return
			}
		default:
			if !viewLabel.MatchString(text) && !viewNumber.MatchString(text) {
				return
			}
		}
		// roots 可能仍引用被选中的 aside 本身，也要清空其内容。
		el.SetText(" ")
	})
}
