/**
 * 文章页 → 移民项目 的站内推荐算法（纯前端，零后端改动）。
 *
 * 背景：审计发现文章页出链 84.7% 指向 /projects，但「文章↔项目」的关联字段
 * 在数据库里全部为空（853 篇 0 条关联）。文章与项目之间因此缺少双向内链，
 * 853 篇文章在站内近乎孤岛。
 *
 * 方案：用文章标题、标签与项目名称、标语做关键词匹配打分，为每篇文章选出
 * 最相关的几个项目，避免无差别地挂满全站项目（那样反而稀释权重）。
 */
export interface RecommendableProject {
  slug: string
  name: string
  tagline?: string
  overview_text?: string
  country?: string
  target_crowd?: string
}

/** 文章底部最多展示四个关联项目，人工关联与自动推荐共用名额。 */
export const ARTICLE_PROJECT_LIMIT = 4

/** 按接口顺序保留首个有效链接，重复项目不占推荐名额。 */
export function articleProjectLinks(projects: RecommendableProject[]) {
  const seen = new Set<string>()
  const links = []
  for (const project of projects) {
    if (!project?.name || !project.slug || seen.has(project.slug)) continue
    seen.add(project.slug)
    links.push({
      name: project.name,
      slug: project.slug,
    })
    if (links.length === ARTICLE_PROJECT_LIMIT) break
  }
  return links
}

/** 中文项目名常见的业务词，作为匹配基线。 */
const DOMAIN_TERMS: Record<string, string[]> = {
  hk: ['香港', '优才', '高才', '专才', '进修', '身份', 'ciEs', 'cies', 'iang', 'talent', 'visa', '永居'],
  us: ['美国', 'eb5', 'eb-5', 'i-526', 'eb1', 'eb-1a', '绿卡', 'uscis', 'uscit', '美国公民'],
  tr: ['土耳其', '护照', '房产', '购房', 'turkey', '安卡拉'],
  pa: ['巴拿马', 'panama', 'fund', '基金'],
  eu: ['欧洲', '希腊', '葡萄牙', '西班牙', '意大利', '德国', '申根', '黄金签证', '居留'],
  cb: ['加勒比', '护照', '圣基茨', '格林纳达', '多米尼克', '安提瓜', '瓦努阿图'],
  sg: ['新加坡', 'gips', '企业', '创业'],
  ca: ['加拿大', '楓葉', '枫叶', '雇主担保', '省提名', 'express entry'],
  au: ['澳大利亚', '澳洲', '雇主担保', 'skillselect'],
  jp: ['日本', '经营管理', '高度人才'],
  kr: ['韩国', 'd-8'],
}

/** 从文本里抽出候选关键词（中文 2-4 字片段 + 英文/型号 token）。 */
function extractTerms(text: string): string[] {
  if (!text) return []

  const terms = new Set<string>()

  // 英文与型号：EB-5、CIES、I-526E 之类
  for (const m of text.matchAll(/[A-Za-z][A-Za-z0-9-]{1,14}/g)) {
    const token = m[0].toLowerCase()
    if (token.length >= 3) terms.add(token)
  }

  // 中文：按业务词表命中（比盲切 2-gram 准得多）
  for (const group of Object.values(DOMAIN_TERMS)) {
    for (const term of group) {
      if (text.toLowerCase().includes(term.toLowerCase())) {
        terms.add(term.toLowerCase())
      }
    }
  }

  // 中文通用业务词
  for (const term of ['移民', '投资', '身份', '居留', '签证', '护照', '绿卡', '子女', '教育', '规划']) {
    if (text.includes(term)) terms.add(term)
  }

  return [...terms]
}

/**
 * 给文章挑选最相关的项目。
 *
 * @param article  文章的可检索文本（标题 + 标签 + 正文摘要）
 * @param projects 候选项目列表
 * @param limit    最多返回几个
 */
export function recommendProjects(
  article: string,
  projects: RecommendableProject[],
  limit = 3,
): RecommendableProject[] {
  if (!article || !projects.length) return []

  const articleTerms = new Set(extractTerms(article))
  if (!articleTerms.size) return []

  const scored = projects.map((project) => {
    const haystack = [project.name, project.tagline, project.country, project.target_crowd]
      .filter(Boolean)
      .join(' ')

    let score = 0
    for (const term of articleTerms) {
      if (term.length < 2) continue
      if (haystack.toLowerCase().includes(term)) {
        // 命中项目名的权重更高
        score += project.name.toLowerCase().includes(term) ? 3 : 1
      }
    }
    return { project, score }
  })

  return scored
    .filter((item) => item.score > 0)
    .sort((a, b) => b.score - a.score || a.project.name.length - b.project.name.length)
    .slice(0, limit)
    .map((item) => item.project)
}
