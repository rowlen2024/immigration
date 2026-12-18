export interface NavItem {
  id: number;
  label: string;
  link: string | null;
  link_type?: string;
  project_id?: number | null;
  children: NavItem[];
  status: boolean;
}

type NavPosition = 'header' | 'footer'

// 项目可能已下架。导航为空或加载失败时仅保留稳定的栏目入口。
const FALLBACK_HEADER: NavItem[] = [
  { id: 1, label: '移民项目', link: '/projects', children: [], status: true },
  {
    id: 4, label: '项目对比', link: '/compare', children: [], status: true,
  },
  {
    id: 5, label: '关于我们', link: '/about', status: true,
    children: [
      { id: 18, label: '公司简介', link: '/about', children: [], status: true },
      { id: 19, label: '成功案例', link: '/cases', children: [], status: true },
      { id: 20, label: '常见问题', link: '/faq', children: [], status: true },
      { id: 21, label: '联系我们', link: '/contact', children: [], status: true },
    ],
  },
];

const FALLBACK_FOOTER: NavItem[] = [
  {
    id: 1, label: '移民项目', link: '', status: true,
    children: [
      { id: 11, label: '项目总览', link: '/projects', children: [], status: true },
      { id: 14, label: '项目对比', link: '/compare', children: [], status: true },
    ],
  },
  {
    id: 2, label: '关于我们', link: '', status: true,
    children: [
      { id: 21, label: '公司简介', link: '/about', children: [], status: true },
      { id: 22, label: '成功案例', link: '/cases', children: [], status: true },
      { id: 23, label: '常见问题', link: '/faq', children: [], status: true },
      { id: 24, label: '联系我们', link: '/contact', children: [], status: true },
    ],
  },
];

export const useNavigation = (position: NavPosition = 'header') => {
  const navigationRequest = useFetch('/api/v1/navigation', {
    key: `public:navigation:${position}`,
    query: { position },
    transform: (response: any) => response?.data ?? response,
  })
  const { data } = navigationRequest
  usePublicDataFreshness([`public:navigation:${position}`])

  const fallback = position === 'footer' ? FALLBACK_FOOTER : FALLBACK_HEADER

  const navItems = computed<NavItem[]>(() => {
    const items = data.value as NavItem[] | null
    return (items && items.length > 0) ? items : fallback
  })

  // 客户端强制刷新（绕过 Nuxt payload 缓存）
  const refreshNavigation = () => {
    refreshNuxtData(`public:navigation:${position}`)
  }

  return { navItems, refreshNavigation, data, ready: navigationRequest };
};
