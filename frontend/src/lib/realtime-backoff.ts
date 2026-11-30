// Backoff cho kết nối realtime: full jitter (ngẫu nhiên trong [0, min(MAX, BASE · 2^attempt)]) để nhiều tab / client mất
// kết nối cùng lúc (server restart) không dồn vào kết nối lại cùng một thời điểm.
export const BACKOFF_BASE_MS = 1_000;
export const BACKOFF_MAX_MS = 30_000;

// attempt tính từ 0 (lần lùi đầu tiên). random tiêm vào để kiểm thử / suy luận dễ.
export function fullJitterDelayMs(attempt: number, random: () => number = Math.random): number {
  const ceiling = Math.min(BACKOFF_MAX_MS, BACKOFF_BASE_MS * 2 ** Math.min(attempt, 16));
  return Math.floor(random() * ceiling);
}
