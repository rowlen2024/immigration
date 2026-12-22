/** 已迁移到独立页面的旧 CMS 标识，仅匹配所在路径的完整标识。 */
export const LEGACY_ABOUT_SLUG = 'about'

/** 旧内容页仍可在后台查看，但浏览器会重定向，不能作为独立收录地址。 */
export const LEGACY_ABOUT_PATH = '/pages/' + LEGACY_ABOUT_SLUG

/** 「关于我们」唯一的规范路径，使用静态入口的更新时间规则。 */
export const ABOUT_PATH = '/about'
