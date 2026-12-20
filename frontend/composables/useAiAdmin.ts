/** AI 管理页沿用后台布局加载的有效权限。授权失败时刷新菜单，避免重复发起付费请求。 */
export const useAiAdmin = (permission: 'ai:manage' | 'ai:skills' | 'ai:policy', dirty: Ref<boolean>) => {
  const { hasPermission, loaded, loadPermissions } = usePermissions();
  const allowed = computed(() => hasPermission(permission));
  const notify = useNotify();
  const api = useApi();

  const confirm = (message: string) => notify.confirm(message).then(() => true, () => false);
  const confirmLeave = () => !dirty.value || confirm('还有未保存的修改，确定放弃并离开？');
  onBeforeRouteLeave(to => to.path === '/admin/login' || confirmLeave());

  const beforeUnload = (event: BeforeUnloadEvent) => {
    if (dirty.value) {
      event.preventDefault();
      event.returnValue = true;
    }
  };
  onMounted(() => window.addEventListener('beforeunload', beforeUnload));
  onBeforeUnmount(() => window.removeEventListener('beforeunload', beforeUnload));

  const handleError = (error: unknown, fallback: string) => {
    const e = error as { response?: { status?: number }; data?: { message?: string } };
    const status = e.response?.status;
    if (status === 403) void loadPermissions();
    // 请求中可能含有未保存的 Token、规则或样例。只使用业务错误中的提示。
    const message = status === 409 ? '版本已变化，请重新加载后核对修改。'
      : status === 429 ? '调用次数达到限制，请稍后手动重试。'
      : status === 403 ? '当前账号无权执行此操作。'
      : e.data?.message || fallback;
    notify.error(null, message);
    return status;
  };

  return { allowed, loaded, loadPermissions, hasPermission, api, confirm, confirmLeave, handleError, notify };
};
