import { ABOUT_PATH, LEGACY_ABOUT_PATH } from './utils/seo-indexing'

// https://nuxt.com/docs/api/configuration/nuxt-config
const SITE_URL = 'https://www.northstarvisa.com'
// 页眉、页脚也有项目链接。公开 HTML 和站点地图须逐次使用当前发布状态。
const publicPage = { headers: { 'cache-control': 'no-store' } }

export default defineNuxtConfig({
  css: ['~/assets/css/variables.css', '~/assets/css/global.css'],

  // 将全局基础样式随首屏 HTML 返回，避免等待入口样式表。
  features: { inlineStyles: true },

  hooks: {
    'build:manifest'(manifest) {
      // Nuxt 入口还引用后台布局和鉴权中间件，只从 SSR 预取提示中排除它们。
      for (const chunk of Object.values(manifest)) {
        if (!chunk.isEntry || !chunk.dynamicImports) continue;
        chunk.dynamicImports = chunk.dynamicImports.filter(id =>
          id !== 'layouts/admin.vue' && id !== 'middleware/auth.ts');
      }
    },
  },

  modules: ['@element-plus/nuxt', '@nuxtjs/sitemap'],

  site: {
    url: SITE_URL,
    name: '北极星移民',
  },

  runtimeConfig: {
    public: {
      siteUrl: SITE_URL,
    },
  },

  sitemap: {
    autoLastmod: true,
    cacheMaxAgeSeconds: false,
    // 数据源有独立的 routeRules，需从自动发现的页面中排除。
    exclude: ['/admin/**', '/preview/**', '/sitemap-urls'],
    sources: ['/sitemap-urls'],
  },

  experimental: {
    // Nuxt 4.7 提前解析组件后，@element-plus/nuxt 1.1.5 无法识别模板里的组件，
    // 会漏掉表格、弹窗等按需样式。升级模块时用后台浏览器回归验证后再移除。
    compilerComponentResolution: false,
    appManifest: false,
    // 数据随 HTML 一起返回，避免为 _payload.json 再渲染一遍。
    payloadExtraction: false,
    // 导航和项目卡片数量较多，悬停或聚焦链接时再预取目标页。
    defaults: {
      nuxtLink: { prefetchOn: { visibility: false, interaction: true } },
    },
  },

  devServer: {
    port: 3000,
  },

  nitro: {
    devProxy: {
      '/api': 'http://localhost:8080',
      '/uploads': 'http://localhost:8080',
    },
    routeRules: {
      '/': publicPage,
      '/projects': publicPage,
      '/projects/**': publicPage,
      '/pages/**': publicPage,
      '/case/**': publicPage,
      '/cases': publicPage,
      '/faq': publicPage,
      '/contact': publicPage,
      '/about': publicPage,
      '/compare': publicPage,
      '/compare/**': publicPage,
      '/sitemap-urls': publicPage,
      '/sitemap.xml': publicPage,
      '/robots.txt': publicPage,

      // Admin — never SSR
      '/admin/**': { ssr: false },

      // Legacy redirects
      '/usa/eb5': { redirect: '/projects/eb5' },
      '/hongkong/cies': { redirect: '/projects/cies' },
      '/panama/property': { redirect: '/projects/panama' },
      [LEGACY_ABOUT_PATH]: { redirect: ABOUT_PATH },
    },
  },

  vite: {
    server: {
      proxy: {
        '/api': {
          target: 'http://localhost:8080',
          changeOrigin: true,
        },
        '/uploads': {
          target: 'http://localhost:8080',
          changeOrigin: true,
        },
      },
    },
    css: {
      preprocessorOptions: {
        scss: {
          additionalData: '',
        },
      },
    },
  },

  app: {
    pageTransition: {
      name: 'page',
      mode: 'out-in',
    },
    head: {
      // 这里只放字符集和视口。
      // title / description 属于可运营文案，一律由后台站点配置 + useSeo 输出，
      // 代码里不内置品牌名与营销文案，避免绕过后台直接改写线上文案。
      meta: [
        { charset: 'utf-8' },
        { name: 'viewport', content: 'width=device-width, initial-scale=1' },
      ],
    },
  },
});
