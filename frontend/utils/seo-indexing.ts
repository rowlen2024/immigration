/** 已迁移到独立页面的旧 CMS 标识，仅匹配所在路径的完整标识。 */
export const LEGACY_ABOUT_SLUG = 'about'

/** 旧内容页仍可在后台查看，但浏览器会重定向，不能作为独立收录地址。 */
export const LEGACY_ABOUT_PATH = '/pages/' + LEGACY_ABOUT_SLUG

/** 「关于我们」唯一的规范路径，使用静态入口的更新时间规则。 */
export const ABOUT_PATH = '/about'

/** 官网、地图和工作台共用的站点根地址，空值由部署配置提供。 */
export function canonicalOrigin(base?: string) {
  const value = base || ''
  if (!/^https?:\/\/[^/?#@\\\s%]+\/?$/i.test(value)) return ''
  try {
    return new URL(value).origin
  } catch {
    return ''
  }
}

/** 公开类目摘要能证明查询当时有项目，收录时还须与详情当前展示的项目一致。 */
export interface CategoryDetail {
  /** 已发布类目编号。 */
  id: number
  /** 用于核对详情路由的标识。 */
  slug: string
  /** 详情当前可见的项目卡片。 */
  projects: unknown[]
}

/** 类目改名或接口异常时留待核实，空类目明确不收录。 */
export function categoryIndexStatus(id: number, slug: string, detail: CategoryDetail | undefined): boolean | null {
  if (detail?.id !== id || detail.slug !== slug || !Array.isArray(detail.projects)) return null
  return detail.projects.length > 0
}
