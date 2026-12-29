// 服务端允许配置的单次模型调用上限，单位为秒。
export const AI_MAX_TIMEOUT_SECONDS = 120;
// 为服务端校验、结果处理和网络传输留出余量，优先显示服务端的超时提示。
export const AI_REQUEST_TIMEOUT_MS = (AI_MAX_TIMEOUT_SECONDS + 10) * 1000;

// 单次请求独立计时。ofetch 内置超时收到响应头后即清除，这里等到读取响应体结束，并允许 SEO 任务整批停止。
export async function withAIRequestTimeout<T>(request: (signal: AbortSignal) => Promise<T>, batch?: AbortSignal): Promise<T> {
  batch?.throwIfAborted();
  const controller = new AbortController();
  // 整批停止时中止当前请求，不将主动取消误报成超时。
  const stop = () => controller.abort();
  batch?.addEventListener('abort', stop, { once: true });
  const timer = setTimeout(() => controller.abort(new DOMException('请求超时，未自动重试。', 'TimeoutError')), AI_REQUEST_TIMEOUT_MS);
  try {
    const data = await request(controller.signal);
    controller.signal.throwIfAborted();
    return data;
  } catch (error) {
    // ofetch 会包装网络异常，按原始中止原因区分超时、主动停止和服务端错误。
    controller.signal.throwIfAborted();
    throw error;
  } finally {
    clearTimeout(timer);
    batch?.removeEventListener('abort', stop);
  }
}

// 只向界面展示本地超时提示，避免网络异常携带请求材料或凭据。
export function aiTimeoutHint(error: unknown, fallback: string) {
  return error instanceof DOMException && error.name === 'TimeoutError' ? error.message : fallback;
}
