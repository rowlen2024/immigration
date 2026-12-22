// 工作台、预览与官网 SSR 使用相同输入和期望文案，避免用实现自身推导期望值。
/** 首页使用站名占位符，默认描述带结尾标点。 */
export const displaySite = {
  site_name: '青岚官网',
  organization_name: '青岚咨询',
  seo_title: '{site_name} - 留学',
  seo_description: '默认描述。',
  canonical_base: 'https://site.test',
}

/** 普通页面使用正文摘要，覆盖行内标记和连续空白。 */
export const displayPage = {
  title: '香港入境计划',
  page_type: 'default',
  meta_title: '',
  meta_description: '',
  content: '<p>香港入境 <em>申请</em>须知。</p>',
}

/** 新闻使用运营配置的标题与描述，已带品牌的标题不重复拼接。 */
export const displayNews = {
  ...displayPage,
  page_type: 'news',
  meta_title: '新闻速递｜青岚',
  meta_description: '新消息。！',
}

/** 类目使用名称和简介。 */
export const displayCategory = {
  name: '创业类',
  intro: '企业经营。',
  seo_title: '',
  seo_description: '',
}

/** 项目组合推广语、概览和投资资料。 */
export const displayProject = {
  name: '创业项目',
  tagline: '经营企业！',
  overview_text: '<p>经营概览。</p>',
  investment_amount: '八万元',
  processing_period: '两月',
  target_crowd: '企业家',
}

/** 各路径的最终标题与描述，顺序与工作台扫描顺序一致。 */
export const displayRows = [
  ['/', '青岚官网 - 留学', '默认描述'],
  ['/pages/current', '香港入境计划 - 青岚官网', '香港入境 申请 须知'],
  ['/pages/bulletin', '新闻速递 - 青岚官网', '新消息'],
  ['/projects/category/current', '创业类 - 青岚官网', '企业经营'],
  ['/projects/current', '创业项目｜八万元｜两月｜经营企业！ - 青岚官网', '经营企业。经营概览。投资金额 八万元，办理周期 两月，适合人群 企业家'],
]
