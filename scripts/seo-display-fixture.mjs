// 官网 SSR、后台预览、浏览器检查和后端检查共用同一份输入与预期文案。
import fixture from './seo-display-fixture.json' with { type: 'json' }

/** 首页使用站名占位符，默认描述带结尾标点。 */
export const displaySite = fixture.site
/** 普通页面使用正文摘要，覆盖行内标记和连续空白。 */
export const displayPage = fixture.page
/** 新闻使用已有品牌的搜索标题和单独的描述。 */
export const displayNews = fixture.news
/** 类目使用名称和简介，空类目仍有展示文案。 */
export const displayCategory = fixture.category
/** 项目组合推广语、概览和投资资料。 */
export const displayProject = fixture.project
/** 项目下架后详情不可访问，工作台不应保留该记录。 */
export const withdrawnProject = fixture.withdrawn
/** 旧内容页与独立关于页面的重定向关系。 */
export const aboutRedirect = fixture.redirect
/** 各路径的最终标题与描述，顺序与全站检查顺序一致。 */
export const displayRows = fixture.rows
