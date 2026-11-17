import { PSMS_CLIENT_HEADER } from "@/lib/psms-client-header";
import { MAX_REFRESH_ATTEMPTS, retryDelayMs, sleep } from "@/lib/refresh-backoff";

// Access token chỉ nằm trong biến của module (bộ nhớ tab): không localStorage / sessionStorage / URL. Refresh token là
// cookie HttpOnly do API đặt, JS không đọc được; chỉ trình duyệt gửi nó tới đường dẫn refresh.

// ok: có access token mới. signed-out: 401/403 (không còn phiên). unavailable: 5xx / 429 / mạng (VẪN CÒN phiên, thử lại sau).
export type RefreshResult = "ok" | "signed-out" | "unavailable";
// signed-out: phiên kết thúc ở tab này. remote-signed-out: người dùng đăng xuất chủ động ở tab khác (BroadcastChannel).
export type AuthEvent = "signed-out" | "remote-signed-out";
type Listener = (event: AuthEvent) => void;

type Options = {
  audience: "citizen" | "admin";
  // Đường dẫn cùng origin (qua rewrite của Next), vd. "/api/auth/refresh".
  refreshPath: string;
};

type Attempt = { result: RefreshResult; retryAfter: string | null; accessToken?: string };

// API nhận kết nối nhưng treo thì fetch không bao giờ xong: Web Lock bị giữ mãi và mọi tab cùng audience đứng theo.
// Hết hạn → AbortError → coi như lỗi tạm (unavailable), phiên vẫn giữ.
const REFRESH_TIMEOUT_MS = 10_000;

export type AccessTokenManager = ReturnType<typeof createAccessTokenManager>;

export function createAccessTokenManager({ audience, refreshPath }: Options) {
  const lockName = `psms-refresh-${audience}`;
  const listeners = new Set<Listener>();
  const isBrowser = typeof window !== "undefined";
  // BroadcastChannel chỉ để đồng bộ ĐĂNG XUẤT giữa các tab. Không dùng để chia sẻ access token hay điều phối refresh.
  const channel = isBrowser && "BroadcastChannel" in window ? new BroadcastChannel(`psms-auth-${audience}`) : null;

  let token: string | null = null;
  // Đã biết tab có phiên hay không (refresh lần đầu xong, hoặc đã đăng nhập / đăng xuất). Chưa biết thì ensureReady refresh.
  // Lỗi tạm thời KHÔNG làm true: lần gọi sau sẽ thử lại.
  let known = false;
  // Tăng mỗi lần đăng xuất / đăng nhập: refresh đang bay mà phiên đã đổi thì bỏ kết quả, không dựng lại token vừa xóa.
  let generation = 0;
  // Số lần refresh đã hoàn tất; auth-fetch dùng để biết một request vừa chờ refresh của chính nó.
  let completedRefreshes = 0;
  let inflight: Promise<RefreshResult> | null = null;

  if (channel) {
    channel.onmessage = (message: MessageEvent) => {
      if (message.data !== "logout") return;
      token = null;
      known = true;
      generation++;
      notify("remote-signed-out");
    };
  }

  function notify(event: AuthEvent) {
    for (const listener of listeners) listener(event);
  }

  async function attemptRefresh(): Promise<Attempt> {
    let response: Response;
    try {
      response = await fetch(refreshPath, {
        method: "POST",
        // Header tùy biến mà form cross-site không gửi được: API dùng nó để chặn CSRF trên endpoint dựa vào cookie.
        headers: PSMS_CLIENT_HEADER,
        credentials: "same-origin",
        cache: "no-store",
        // Tín hiệu này cũng áp cho việc đọc body ở dưới, nên body treo cũng bị cắt.
        signal: AbortSignal.timeout(REFRESH_TIMEOUT_MS),
      });
    } catch {
      return { result: "unavailable", retryAfter: null };
    }
    // 401: refresh token thiếu / hết hạn / bị thu hồi (API đã xóa cookie). 403: CSRF hoặc tài khoản bị khóa.
    if (response.status === 401 || response.status === 403) return { result: "signed-out", retryAfter: null };
    if (!response.ok) return { result: "unavailable", retryAfter: response.headers.get("Retry-After") };
    try {
      const body = (await response.json()) as { access_token?: unknown };
      if (typeof body.access_token === "string" && body.access_token) {
        return { result: "ok", retryAfter: null, accessToken: body.access_token };
      }
    } catch {
      // Thân trả về không đọc được: coi như lỗi tạm.
    }
    return { result: "unavailable", retryAfter: null };
  }

  // Web Locks: chỉ một tab gọi /refresh tại một thời điểm. Refresh token dùng một lần và máy chủ không có thời gian ân hạn,
  // nên tab vào lock sau phải gửi cookie MỚI (trình duyệt đã lưu từ lần xoay trước) chứ không phải cookie cũ -> không bị coi là
  // tái sử dụng token. Trình duyệt không có Web Locks thì chạy thẳng (rủi ro thấp, mọi trình duyệt hiện hành đều có).
  async function underLock<T>(task: () => Promise<T>): Promise<T> {
    return typeof navigator !== "undefined" && navigator.locks ? await navigator.locks.request(lockName, task) : task();
  }

  async function runRefresh(): Promise<RefreshResult> {
    const startedIn = generation;
    for (let attempt = 0; ; attempt++) {
      // Mỗi lần thử tự lấy lock riêng để thời gian chờ lùi không giữ lock của các tab khác.
      const { result, retryAfter, accessToken } = await underLock(attemptRefresh);
      // Đăng xuất / đăng nhập xảy ra trong lúc chờ: kết quả này đã cũ, giữ nguyên trạng thái mới (không dựng lại token vừa xóa).
      if (generation !== startedIn) return token ? "ok" : "signed-out";
      if (result === "ok" && accessToken) {
        token = accessToken;
        known = true;
        return result;
      }
      if (result === "signed-out") {
        token = null;
        known = true;
        return result;
      }
      if (attempt + 1 >= MAX_REFRESH_ATTEMPTS) return result;
      await sleep(retryDelayMs(attempt, retryAfter));
    }
  }

  // refresh: single-flight trong tab. Mọi lời gọi đồng thời (nhiều request cùng 401, React StrictMode chạy effect hai lần)
  // dùng chung một Promise nên chỉ một /refresh rời tab; Web Locks lo phần giữa các tab.
  function refresh(): Promise<RefreshResult> {
    if (!isBrowser) return Promise.resolve("signed-out");
    inflight ??= runRefresh().finally(() => {
      completedRefreshes++;
      inflight = null;
    });
    return inflight;
  }

  return {
    getToken: () => token,
    refreshCount: () => completedRefreshes,
    refresh,
    // ensureReady: chờ đến khi biết tab có phiên hay chưa. Chưa biết thì refresh một lần (bootstrap sau khi mở / tải lại tab).
    async ensureReady(): Promise<RefreshResult> {
      if (token) return "ok";
      if (known || !isBrowser) return "signed-out";
      return refresh();
    },
    // setSession: sau đăng nhập / đổi mật khẩu (API trả access token của phiên mới).
    setSession(accessToken: string) {
      token = accessToken;
      known = true;
      generation++;
    },
    // clear: kết thúc phiên ở tab này. broadcast = true khi người dùng đăng xuất (hoặc tài khoản bị khóa) để các tab khác về
    // khách; hết phiên tự nhiên (401) thì để mỗi tab tự phát hiện.
    clear({ broadcast = false }: { broadcast?: boolean } = {}) {
      token = null;
      known = true;
      generation++;
      notify("signed-out");
      if (broadcast) channel?.postMessage("logout");
    },
    subscribe(listener: Listener): () => void {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
  };
}
