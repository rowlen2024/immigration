package workbenchseo

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

func TestArticleDisplay(t *testing.T) {
	site := Site{SiteName: "青岚官网", OrganizationName: "北极星公司", SEODescription: " 默认描述！"}
	cases := []struct {
		name string
		page model.Page
		want articleResult
	}{
		{
			"原始标题与正文",
			model.Page{
				Title:   "申请指南｜青岚",
				Content: "<SCRIPT src='/'>不公开</SCRIPT><p>通行&nbsp;政策</p><style>隐藏</style>&amp;lt;事项&gt; 。",
			},
			articleResult{
				Title:       "申请指南 - 青岚官网",
				Description: "通行 政策 <事项>",
				Issues:      []string{"内容回退"},
			},
		},
		{
			"站名占位符",
			model.Page{
				MetaTitle:       "{site_name} - 申请指南",
				MetaDescription: "说明。",
			},
			articleResult{
				Title:       "青岚官网 - 申请指南",
				Description: "说明",
			},
		},
		{
			"公司名",
			model.Page{
				MetaTitle:       "北极星公司公告",
				MetaDescription: " 说明。",
			},
			articleResult{
				Title:       "北极星公司公告",
				Description: "说明",
			},
		},
		{
			"已重复拼接品牌",
			model.Page{
				MetaTitle:       "公告|青岚官网|青岚官网",
				MetaDescription: "说明",
			},
			articleResult{
				Title:       "公告 - 青岚官网",
				Description: "说明",
			},
		},
		{
			"全站回退",
			model.Page{
				Content: "<style>隐藏</style>",
			},
			articleResult{
				Title:       "青岚官网",
				Description: "默认描述",
				Issues:      []string{"全站回退"},
			},
		},
		{
			"同时回退",
			model.Page{
				Title: "公告",
			},
			articleResult{
				Title:       "公告 - 青岚官网",
				Description: "默认描述",
				Issues:      []string{"全站回退", "内容回退"},
			},
		},
		{
			"最终缺失",
			model.Page{
				MetaTitle:       "指南",
				MetaDescription: "！；",
			},
			articleResult{
				Title:  "指南 - 青岚官网",
				Issues: []string{"描述缺失"},
			},
		},
		{
			"旧页面重定向",
			model.Page{
				Slug:            "about",
				MetaTitle:       "公司",
				MetaDescription: "说明",
			},
			articleResult{
				Issues: []string{"不收录"},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := analyzeArticles(site, []model.Page{tc.page})[tc.page.ID]
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
	empty := analyzeArticles(Site{}, []model.Page{{ID: 1}})[1]
	if !slices.Equal(empty.Issues, []string{"标题缺失", "描述缺失"}) {
		t.Fatalf("empty: %+v", empty)
	}
	prefix := strings.Repeat("中", 156) + "😀字"
	if got := summary("<p>"+prefix+"，更多</p>", 160); got != prefix+"…" {
		t.Fatalf("summary: %q", got)
	}
}

func TestSimilarityThreshold(t *testing.T) {
	titles := []string{"ABCDEFG", "ABCDEFGH", "ABCDEFGHIJK", "ABCDEZGHIJK", "ABQQEFGHIJK"}
	pages := make([]model.Page, len(titles))
	for i, title := range titles {
		pages[i] = model.Page{ID: uint64(i + 1), MetaTitle: title, MetaDescription: title}
	}
	// 第 1 篇不足 8 字，第 3、4 篇有 8/10 个相同双字，刚好达到阈值。
	want := [][]uint64{nil, {3}, {2, 4}, {3}, nil}
	rows := analyzeArticles(Site{SiteName: "青岚官网"}, pages)
	for i, p := range pages {
		if got := rows[p.ID].Related; !slices.Equal(got, want[i]) {
			t.Errorf("%s: got %v, want %v", p.MetaTitle, got, want[i])
		}
	}
}

// 与 scripts/test-seo-audit.mjs 使用同一跨页样例。
func TestArticleConflicts(t *testing.T) {
	pages := make([]model.Page, 21)
	for i := range pages {
		pages[i] = model.Page{ID: uint64(i + 1), MetaTitle: fmt.Sprintf("公告第%d条", i), MetaDescription: fmt.Sprintf("事项%d", i)}
	}
	pages[0].MetaTitle = "香港高才通 ２０２６ 年度申请条件详解｜青岚"
	pages[20].MetaTitle = "{site_name} - 香港高才通2026年度申请条件详解"
	pages[20].PageType = "news"
	pages[1].MetaTitle = "香港高才通2026年度申请条件详解版"
	pages[2].MetaTitle = "香港高才通2027年度申请条件详解"
	pages[3].MetaTitle = "新加坡高才通2026年度申请条件详解"
	pages[4].MetaDescription = "事项 ０。"
	pages[5].MetaTitle = "2.5年"
	pages[6].MetaTitle = "25年"
	pages[7].MetaDescription = ""
	pages[8].MetaDescription = ""
	pages[9].Slug = "about"
	pages[9].MetaDescription = pages[4].MetaDescription
	out := analyzeArticles(Site{
		SiteName:       "青岚官网",
		SEODescription: "站点描述",
	}, pages)
	for _, pair := range []struct {
		a, b  uint64
		issue string
	}{
		{1, 21, "标题重复"}, {1, 2, "标题相似"}, {2, 21, "标题相似"}, {1, 5, "描述重复"},
	} {
		a, b := out[pair.a], out[pair.b]
		if !slices.Contains(a.Issues, pair.issue) || !slices.Contains(b.Issues, pair.issue) ||
			!slices.Contains(a.Related, pair.b) || !slices.Contains(b.Related, pair.a) {
			t.Errorf("%s: %+v, %+v", pair.issue, a, b)
		}
	}
	for _, id := range []uint64{2, 3, 4, 6, 7} {
		if slices.Contains(out[id].Issues, "标题重复") {
			t.Errorf("unexpected exact match: %+v", out[id])
		}
	}
	for _, id := range []uint64{8, 9, 10} {
		if len(out[id].Related) != 0 {
			t.Errorf("site description or redirect: %+v", out[id])
		}
	}
}

func TestConflictSampleBound(t *testing.T) {
	pages := make([]model.Page, 2000)
	for i := range pages {
		pages[i] = model.Page{ID: uint64(i + 1), MetaTitle: "申请需要满足哪些基本条件", MetaDescription: "同一个描述"}
	}
	pages[0].MetaDescription = "另一描述"
	pages[1998].MetaTitle += "啊"
	pages[1999].MetaTitle = "其他标题"
	pages[1999].MetaDescription = "另一描述"
	out := analyzeArticles(Site{}, pages)
	if len(out[1].Issues) != 3 || !slices.Contains(out[1].Related, uint64(1999)) || !slices.Contains(out[1].Related, uint64(2000)) {
		t.Errorf("should include all issue types: %+v", out[1])
	}
	for id, result := range out {
		if len(result.Related) == 0 || len(result.Related) > maxRelated || slices.Contains(result.Related, id) {
			t.Fatalf("invalid sample: %d %+v", id, result)
		}
	}
}

func TestCacheUsesActualFields(t *testing.T) {
	var cache Cache
	pages := []model.Page{{ID: 1, Title: "原稿", Content: "第一版"}}
	first := cache.analyzeArticles(Site{}, pages, false)
	cached := cache.analyzeArticles(Site{}, pages, false)
	refreshed := cache.analyzeArticles(Site{}, pages, true)
	if &first[1].Issues[0] != &cached[1].Issues[0] || &refreshed[1].Issues[0] == &first[1].Issues[0] {
		t.Fatal("expected reuse then forced refresh")
	}
	pages[0].Content = "第二版"
	if cache.analyzeArticles(Site{}, pages, false)[1].Description != "第二版" || first[1].Description != "第一版" {
		t.Fatal("stale or modified result")
	}
	pages[0].MetaTitle = "新标题"
	pages[0].MetaDescription = "新摘要"
	if got := cache.analyzeArticles(Site{}, pages, false)[1]; got.Title != "新标题" || got.Description != "新摘要" || len(got.Issues) != 0 {
		t.Fatalf("metadata: %+v", got)
	}
	var group sync.WaitGroup
	for i := range 16 {
		group.Add(1)
		go func() {
			defer group.Done()
			name := fmt.Sprintf("站点%d", i)
			if got := cache.analyzeArticles(Site{SiteName: name}, pages, false)[1].Title; got != "新标题 - "+name {
				t.Errorf("config: %q", got)
			}
		}()
	}
	group.Wait()
	if len(cache.analyzeArticles(Site{}, nil, false)) != 0 {
		t.Error("removed pages retained")
	}
}

// articleResult 把文章样例的对照位置还原成编号，便于核对查重和缓存。
type articleResult struct {
	// Title 是最终展示标题。
	Title string
	// Description 是最终展示描述。
	Description string
	// Issues 是检查问题。
	Issues []string
	// Related 仅记录文章样例的对照编号。
	Related []uint64
}

// analyzeArticles 用单独的检查缓存运行一组文章样例。
func analyzeArticles(site Site, pages []model.Page) map[uint64]articleResult {
	return new(Cache).analyzeArticles(site, pages, false)
}

// analyzeArticles 在指定缓存上运行文章样例，保留原问题切片供复用测试。
func (c *Cache) analyzeArticles(site Site, pages []model.Page, refresh bool) map[uint64]articleResult {
	sources := make([]repository.WorkbenchSource, len(pages))
	for i := range pages {
		sources[i] = articleSource(&pages[i])
	}
	index := c.check(site, repository.WorkbenchScope{Pages: true}, sources, refresh)
	results := make(map[uint64]articleResult, len(pages))
	for i := range index.Rows {
		row := &index.Rows[i]
		result := articleResult{
			Title:       row.Item.Title,
			Description: row.Item.Description,
			Issues:      row.Item.Issues,
		}
		for _, j := range row.Others {
			result.Related = append(result.Related, pages[j].ID)
		}
		results[row.Item.ID] = result
	}
	return results
}
