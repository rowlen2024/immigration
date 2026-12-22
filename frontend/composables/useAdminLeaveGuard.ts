/** 未保存时保护后台表单的站内切换、刷新及关闭操作。 */
export function useAdminLeaveGuard(dirty: Ref<boolean>) {
  // 站内切换和主动重新加载共用放弃确认。
  const notify = useNotify();
  /** 仅当用户明确放弃或表单未更改时允许离开。 */
  const confirmLeave = () => !dirty.value || notify.confirm('还有未保存的修改，确定放弃并离开？').then(() => true, () => false);
  onBeforeRouteLeave(to => to.path === '/admin/login' || confirmLeave());

  /** 刷新和关闭页面时使用浏览器原生提示。 */
  const beforeUnload = (event: BeforeUnloadEvent) => {
    if (dirty.value) {
      event.preventDefault();
      event.returnValue = true;
    }
  };
  onMounted(() => window.addEventListener('beforeunload', beforeUnload));
  onBeforeUnmount(() => window.removeEventListener('beforeunload', beforeUnload));
  return confirmLeave;
}
