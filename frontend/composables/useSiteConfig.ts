import { canonicalOrigin } from '~/utils/seo-indexing'

export interface PublicSiteConfig {
  site_name: string;
  site_logo: string;
  site_favicon: string;
  seo_title: string;
  seo_description: string;
  seo_keywords: string;
  og_image: string;
  canonical_base: string;
  // hero_title 是首页首屏的 H1 文案，与 seo_title 分开管理：
  // seo_title 用于搜索结果标题（含品牌后缀），hero_title 是页面主旨。
  hero_title: string;
  organization_name: string;
  organization_description: string;
  organization_logo: string;
  organization_url: string;
  same_as: string[];
  contact_phone: string;
  contact_phone_2: string;
  contact_email: string;
  contact_address: string;
  contact_wechat: string;
  contact_wechat_mp: string;
  contact_wechat_video: string;
  ga_tracking_id: string;
  baidu_tongji_id: string;
  custom_head_code: string;
  custom_body_code: string;
  copyright_text: string;
  icp_number: string;
  footer_tagline: string;
}

export const useMygoSiteConfig = () => {
  const { data } = useFetch('/api/v1/site-config', {
    key: 'public:site-config',
    onResponse: usePublicSnapshot('public:site-config'),
    // 同次 SSR 内并发调用共享请求，后渲染的组件直接读取本次 payload。
    dedupe: 'defer',
    getCachedData: import.meta.server
      ? (key, app, ctx) => ctx.cause === 'initial' ? app.payload.data[key] : undefined
      : undefined,
    transform: (response: any) => response?.data ?? response,
  })

  // 部署地址同时供页面规范链接、结构化数据及站点地图使用。
  const defaultOrigin = canonicalOrigin(useRuntimeConfig().public.siteUrl)
  const siteConfig = computed<PublicSiteConfig | null>(() => {
    const config = data.value as PublicSiteConfig | null
    if (!config) return null
    return {
      ...config,
      canonical_base: canonicalOrigin(config.canonical_base) || defaultOrigin,
    }
  })
  usePublicDataFreshness(['public:site-config'])

  // 客户端强制刷新（绕过 Nuxt payload 缓存）
  const refreshSiteConfig = () => {
    refreshNuxtData('public:site-config')
  }

  return { siteConfig, refreshSiteConfig, data }
}
