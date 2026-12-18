// https://nuxt.com/docs/api/configuration/nuxt-config
const SITE_URL = 'https://www.northstarvisa.com'
// 页眉、页脚也有项目链接。公开 HTML 和站点地图须逐次使用当前发布状态。
const publicPage = { headers: { 'cache-control': 'no-store' } }

export default defineNuxtConfig({
  // admin.css 只在后台布局里引入：它有 934 行，占全局 CSS 的 63%，
  // 历史实现下所有公开页面都在下载这部分无用样式。
  css: ['~/assets/css/variables.css', '~/assets/css/global.css'],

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

      // Admin — never SSR
      '/admin/**': { ssr: false },

      // Legacy redirects
      '/usa/eb5': { redirect: '/projects/eb5' },
      '/hongkong/cies': { redirect: '/projects/cies' },
      '/panama/property': { redirect: '/projects/panama' },
      '/pages/about': { redirect : '/about'}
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
      // 这里只放「技术性」默认头信息（字符集、视口、字体预连接）。
      // title / description 属于可运营文案，一律由后台站点配置 + useSeo 输出，
      // 代码里不内置品牌名与营销文案，避免绕过后台直接改写线上文案。
      meta: [
        { charset: 'utf-8' },
        { name: 'viewport', content: 'width=device-width, initial-scale=1' },
      ],
      link: [
        // Google Fonts 在中国大陆经常超时，stylesheet 是 render-blocking，
        // 一旦超时首屏会白屏等待 5-20 秒。
        // 改为异步加载：先渲染系统字体兜底链（variables.css 已配置 PingFang SC 等），
        // 字体到位后再切换，既不阻塞首屏，也不依赖境外 CDN 的可用性。
        // 用 preload + onload 切换 rel 的标准写法，避免与 media="print" 方案重复下载。
        {
          rel: 'preconnect',
          href: 'https://fonts.googleapis.com',
        },
        {
          rel: 'preconnect',
          href: 'https://fonts.gstatic.com',
          crossorigin: 'anonymous',
        },
        {
          rel: 'preload',
          href: 'https://fonts.googleapis.com/css2?family=Noto+Sans+SC:wght@300;400;500;700&family=Noto+Serif+SC:wght@400;600;700&display=swap',
          as: 'style',
          onload: "this.rel='stylesheet'; this.onload=null;",
        },
      ],
    },
  },
});
