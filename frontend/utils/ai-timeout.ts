export const AI_MAX_TIMEOUT_SECONDS = 120;
// 为服务端校验、结果处理和网络传输留出余量，优先显示服务端的超时提示。
export const AI_REQUEST_TIMEOUT_MS = (AI_MAX_TIMEOUT_SECONDS + 10) * 1000;

// ofetch 已指定 signal 时不会创建超时计时器。每一条生成独立计时，同时响应整批停止。
export async function withAIRequestTimeout<T>(batch: AbortSignal, request: (signal: AbortSignal) => Promise<T>): Promise<T> {
  const controller = new AbortController();
  const stop = () => controller.abort();
  if (batch.aborted) throw new DOMException('已停止', 'AbortError');
  batch.addEventListener('abort', stop, { once: true });
  const timer = setTimeout(stop, AI_REQUEST_TIMEOUT_MS);
  try {
    return await request(controller.signal);
  } catch (err) {
    if (controller.signal.aborted && !batch.aborted) throw new DOMException('模型响应超时', 'TimeoutError');
    throw err;
  } finally {
    clearTimeout(timer);
    batch.removeEventListener('abort', stop);
  }
}
