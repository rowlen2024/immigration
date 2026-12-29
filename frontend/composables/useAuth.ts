function decodeJwt(token: string): Record<string, unknown> | null {
  try {
    const payload = token.split('.')[1];
    if (!payload) return null;
    const base64 = payload.replace(/-/g, '+').replace(/_/g, '/');
    const decoded = atob(base64);
    return JSON.parse(decoded);
  } catch {
    return null;
  }
}

// 工作台草稿只在当前登录会话内有效。凭据不放入 Nuxt 状态、路由或草稿中。
let seoSessionToken: string | null | undefined;

export const useAdminSeoSession = () => {
  const session = useState('admin-seo-session', () => 0);
  const handoff = useState<unknown>('seo-handoff', () => null);
  const correction = useState<unknown>('correction-selection', () => null);
  const queue = useState<unknown>('seo-workbench-queue', () => null);
  const filters = useState<unknown>('seo-workbench-return', () => null);
  /** 未保存的搜索文案和生成建议随工作台一并撤销。 */
  const notes = useState<unknown>('seo-review-notes', () => ({}));
  // 仅撤销工作台队列及尚未领取的建议，保留当前会话和已经打开的编辑表单。
  const discardWorkbench = () => {
    correction.value = handoff.value = queue.value = filters.value = null;
    notes.value = {};
  };
  const current = () => import.meta.client ? localStorage.getItem('token') : null;
  const clear = () => {
    if (!import.meta.client) return;
    seoSessionToken = current();
    discardWorkbench();
    session.value++;
  };
  const sync = () => {
    if (seoSessionToken !== current()) clear();
  };
  if (import.meta.client) {
    sync();
    if (getCurrentInstance()) {
      window.addEventListener('storage', sync);
      onScopeDispose(() => window.removeEventListener('storage', sync));
    }
  }
  return {
    session: readonly(session),
    clear,
    discardWorkbench,
    valid(id: number) {
      sync();
      return !!seoSessionToken && session.value === id;
    },
  };
};

export const useAuth = () => {
  const seoSession = useAdminSeoSession();
  const token = ref<string | null>(null);
  const user = ref<Record<string, unknown> | null>(null);

  if (import.meta.client) {
    const storedToken = localStorage.getItem('token');
    if (storedToken) {
      token.value = storedToken;
      user.value = decodeJwt(storedToken);
    }
  }

  const isAuthenticated = computed(() => !!token.value);

  const login = async (credentials: { username: string; password: string }) => {
    const api = useApi();
    const response = await api<{ access_token: string }>(
      '/auth/login',
      {
        method: 'POST',
        body: credentials,
      }
    );

    token.value = response.access_token;
    user.value = decodeJwt(response.access_token);

    if (import.meta.client) {
      localStorage.setItem('token', response.access_token);
      seoSession.clear();
    }
  };

  const logout = () => {
    const { clearPermissions } = usePermissions();
    clearPermissions();

    token.value = null;
    user.value = null;

    if (import.meta.client) {
      localStorage.removeItem('token');
      localStorage.removeItem('user');
      seoSession.clear();
    }

    const router = useRouter();
    router.push('/admin/login');
  };

  const refresh = async () => {
    try {
      const api = useApi();
      const response = await api<{ access_token: string }>(
        '/auth/refresh',
        { method: 'POST' }
      );

      token.value = response.access_token;
      user.value = decodeJwt(response.access_token);

      if (import.meta.client) {
        localStorage.setItem('token', response.access_token);
        seoSession.clear();
      }
    } catch {
      logout();
    }
  };

  return {
    token,
    user,
    isAuthenticated,
    login,
    logout,
    refresh,
  };
};
