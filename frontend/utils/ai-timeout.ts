export const AI_MAX_TIMEOUT_SECONDS = 30;
// 为服务端校验、结果处理和网络传输留出余量，优先显示服务端的超时提示。
export const AI_REQUEST_TIMEOUT_MS = (AI_MAX_TIMEOUT_SECONDS + 10) * 1000;
