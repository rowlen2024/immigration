/** 网站权限分组同时用于菜单、权限分配和编辑表单。 */
export const sitePermissionLabels = {
  /** 基础资料、首页 H1、公开联系方式及页脚。 */
  settings: '网站基础信息',
  /** 搜索文案、分享图和机构结构化数据。 */
  seo: '网站 SEO',
  /** 站点首选域名。 */
  canonical: '规范域名',
  /** 统计标识及自定义脚本。 */
  integration: '第三方集成',
  /** 联系咨询的接收邮箱。 */
  notification: '咨询通知',
};

/** 网站管理页只需任一分组的读取权限。 */
export const siteReadPermissions = Object.keys(sitePermissionLabels).map(domain => domain + ':read');

/** 工作台首页一行沿用网站基础读取权限，跳转编辑另需 SEO 读写。 */
export const homeSeoEditPermissions = ['settings:read', 'seo:read', 'seo:write'];
