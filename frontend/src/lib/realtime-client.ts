import type { RefreshResult } from "@/lib/access-token-manager";
import type { RealtimeBus } from "@/lib/realtime-event-bus";
import { fullJitterDelayMs } from "@/lib/realtime-backoff";
import { isTokenFresh } from "@/lib/realtime-token";

// Client WebSocket tới gateway realtime (không phụ thuộc React). Giao thức:
//   C->S {"type":"auth","token":"<access JWT>"} đúng một lần sau khi mở (token KHÔNG nằm trong URL), sau đó client không gửi gì nữa
//   S->C {"type":"auth_ok","expires_at":...} | {"type":"<sự kiện>","data":{...}} | {"type":"resync"}
//
// Máy trạng thái (mỗi nhánh đều kết thúc ở "waiting" / "connecting" / "stopped"):
//   idle --start--> connecting --(lấy token, mở socket)--> authenticating --auth_ok--> connected
//   mọi trạng thái --stop--> stopped (cuối, không kết nối lại)
//   authenticating/connected --close--> theo mã đóng:
//     4001 token hết hạn      : lấy token còn hạn (dùng lại nếu còn, không thì refresh) -> connecting NGAY
//     4003 phiên bị thu hồi   : refresh: signed-out -> kết thúc phiên; ok -> connecting NGAY; unavailable -> waiting
//     1008 xác thực lỗi       : refresh: signed-out -> kết thúc phiên; còn lại -> waiting (không lặp chặt)
//     1011 / 1013 / 1001 / rớt mạng / auth_ok không tới: -> waiting (backoff full jitter 1s -> 30s)
//   waiting --hết giờ--> connecting
// "NGAY" chỉ cho tối đa MAX_IMMEDIATE lần liên tiếp chưa có auth_ok; quá thì lùi như thường (tránh vòng lặp khi đồng hồ lệch).
// "Kết thúc phiên" (refresh trả signed-out ở bất kỳ nhánh nào): tokens.clear() để giao diện về khách như khi API trả 401 mà
// refresh không cứu được (refresh chỉ xóa token, không phát sự kiện signed-out), rồi stopped.

export type RealtimeTokens = {
  getToken: () => string | null;
  refresh: () => Promise<RefreshResult>;
  clear: () => void;
};
type Options = { url: string; tokens: RealtimeTokens; bus: RealtimeBus };
export type RealtimeClient = { start: () => void; stop: () => void };

const AUTH_TIMEOUT_MS = 10_000; // server đóng sau 5s nếu thiếu auth; đây là lưới an toàn phía client
const HEALTHY_MS = 10_000; // sống quá ngưỡng này sau auth_ok thì coi là khỏe: reset backoff
const MAX_IMMEDIATE = 2;

const CLOSE_TOKEN_EXPIRED = 4001;
const CLOSE_SESSIONS_REVOKED = 4003;
const CLOSE_POLICY = 1008;

type State = "idle" | "connecting" | "authenticating" | "connected" | "waiting" | "stopped";

export function createRealtimeClient({ url, tokens, bus }: Options): RealtimeClient {
  let state: State = "idle";
  let socket: WebSocket | null = null;
  let timer: ReturnType<typeof setTimeout> | null = null;
  let attempt = 0; // số lần lùi liên tiếp chưa khỏe
  let immediate = 0; // số lần kết nối lại ngay liên tiếp chưa có auth_ok
  let authedAt = 0;
  let everConnected = false;

  const clearTimer = () => {
    if (timer) clearTimeout(timer);
    timer = null;
  };
  // TypeScript thu hẹp `state` sau các phép gán; sau mỗi await cần đọc lại giá trị thật (stop có thể chạy trong lúc chờ).
  const stopped = () => (state as State) === "stopped";

  function wait() {
    if (stopped()) return;
    state = "waiting";
    timer = setTimeout(() => void connect(), fullJitterDelayMs(attempt++));
  }

  // Kết nối lại không chờ (4001 / 4003 xử lý xong), nhưng có trần để không quay vòng.
  function retryNow() {
    if (immediate++ >= MAX_IMMEDIATE) return wait();
    void connect();
  }

  // Token dùng cho lần kết nối: giữ token hiện có nếu còn hạn, không thì refresh.
  async function usableToken(): Promise<string | "stop" | "retry"> {
    const current = tokens.getToken();
    if (isTokenFresh(current)) return current;
    const result = await tokens.refresh();
    if (result === "signed-out") return "stop";
    const next = tokens.getToken();
    return result === "ok" && isTokenFresh(next) ? next : "retry";
  }

  async function connect() {
    if (stopped()) return;
    clearTimer();
    state = "connecting";
    const token = await usableToken();
    if (stopped()) return;
    if (token === "stop") return endSession();
    if (token === "retry") return wait();

    let ws: WebSocket;
    try {
      ws = new WebSocket(url);
    } catch {
      return wait(); // URL sai định dạng...
    }
    socket = ws;
    state = "authenticating";
    // Lưới an toàn: auth_ok không về thì đóng (server cũng đóng sau 5s) rồi lùi.
    timer = setTimeout(() => ws.close(), AUTH_TIMEOUT_MS);
    ws.onopen = () => {
      if (socket === ws) ws.send(JSON.stringify({ type: "auth", token })); // lần gửi DUY NHẤT
    };
    ws.onmessage = (event) => {
      if (socket === ws) handleMessage(event.data);
    };
    ws.onclose = (event) => {
      if (socket === ws) void handleClose(event.code);
    };
    // Lỗi socket luôn kéo theo close: để onclose quyết định, không log (tránh lộ URL / token).
    ws.onerror = () => undefined;
  }

  function handleMessage(raw: unknown) {
    if (typeof raw !== "string") return;
    let message: { type?: unknown; data?: unknown };
    try {
      message = JSON.parse(raw) as { type?: unknown; data?: unknown };
    } catch {
      return;
    }
    if (typeof message.type !== "string") return;
    if (message.type === "auth_ok") {
      if (state !== "authenticating") return;
      clearTimer();
      state = "connected";
      authedAt = Date.now();
      immediate = 0;
      if (everConnected) bus.emit("reconnected", undefined);
      everConnected = true;
      return;
    }
    if (state === "connected") bus.emit(message.type, message.data);
  }

  async function handleClose(code: number) {
    clearTimer();
    socket = null;
    if (stopped()) return;
    if (state === "connected" && Date.now() - authedAt >= HEALTHY_MS) attempt = 0;
    state = "connecting";
    if (code === CLOSE_TOKEN_EXPIRED) {
      const token = await usableToken();
      if (stopped()) return;
      if (token === "stop") return endSession();
      return token === "retry" ? wait() : retryNow();
    }
    if (code === CLOSE_SESSIONS_REVOKED || code === CLOSE_POLICY) {
      const result = await tokens.refresh();
      if (stopped()) return;
      if (result === "signed-out") return endSession();
      // 4003 + refresh ok: phiên mới, kết nối ngay. 1008 luôn lùi để không lặp chặt khi server vẫn từ chối.
      return code === CLOSE_SESSIONS_REVOKED && result === "ok" ? retryNow() : wait();
    }
    wait(); // rớt mạng / 1011 / 1013 / 1001 / mã khác
  }

  // Phiên đã hết (refresh trả signed-out): báo token manager để mọi nơi đang nghe "signed-out" về khách, rồi dừng hẳn.
  function endSession() {
    stop();
    tokens.clear();
  }

  function stop() {
    state = "stopped";
    clearTimer();
    const ws = socket;
    socket = null; // handler của socket cũ tự bỏ qua
    if (ws && ws.readyState <= WebSocket.OPEN) ws.close(1000);
  }

  return {
    start() {
      if (state === "idle") void connect();
    },
    stop,
  };
}
