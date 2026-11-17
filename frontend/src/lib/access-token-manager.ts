import { PSMS_CLIENT_HEADER } from "@/lib/psms-client-header";
import { MAX_REFRESH_ATTEMPTS, retryDelayMs, settleWithin, sleep } from "@/lib/refresh-backoff";

// Access token chỉ nằm trong biến của module (bộ nhớ tab): không localStorage / sessionStorage / URL. Refresh token là
// cookie HttpOnly do API đặt, JS không đọc được; chỉ trình duyệt gửi nó tới đường dẫn refresh.

// ok: có access token mới. signed-out: 401/403 (không còn phiên). unavailable: 5xx / 429 / 409 lặp lại / API không trả lời
// (VẪN CÒN phiên, thử lại sau).
export type RefreshResult = "ok" | "signed-out" | "unavailable";
// signed-out: phiên kết thúc ở tab này. remote-signed-out: người dùng đăng xuất chủ động ở tab khác (BroadcastChannel).
export type AuthEvent = "signed-out" | "remote-signed-out";
type Listener = (event: AuthEvent) => void;

type Options = {
  audience: "citizen" | "admin";
  // Đường dẫn cùng origin (qua rewrite của Next), vd. "/api/auth/refresh".
  refreshPath: string;
};

// superseded (chỉ dùng bên trong): 409 refresh_superseded, request khác vừa xoay refresh token trong cửa sổ 10 giây của
// API. Phiên vẫn còn, thử lại sau SUPERSEDED_RETRY_MS chứ không lùi theo cấp số nhân.
// no-answer (chỉ dùng bên trong): API không trả lời (lỗi mạng, quá hạn chờ, request trước còn treo, 500 / 502 / 504 của
// proxy), nên không biết token đã bị xoay chưa. KHÔNG gửi lại cookie đang có: nếu API đã xoay mà response chưa về thì đó
// là token cũ, gửi lại quá 10 giây là reuse (thu hồi cả phiên, ghi auth.token_reuse giả). Thao tác kế tiếp mới thử lại.
type Attempt = { result: RefreshResult | "superseded" | "no-answer"; retryAfter: string | null; accessToken?: string };
const NO_ANSWER: Attempt = { result: "no-answer", retryAfter: null };
// 409 và response của request thắng (mang Set-Cookie token mới) rời API gần như cùng lúc; chờ một nhịp ngắn để trình duyệt
// kịp lưu cookie mới, không thì cả 3 lần thử có thể cùng gửi cookie cũ trong vài mili giây.
const SUPERSEDED_RETRY_MS = 200;

// Người gọi chờ một lần /refresh (gồm cả chờ lock của tab khác) tối đa chừng này rồi nhận unavailable: API treo không được
// làm UI và mọi tab cùng audience đứng theo.
const REFRESH_WAIT_MS = 10_000;
// Hết REFRESH_WAIT_MS KHÔNG hủy request: API có thể đã xoay token, hủy thì Set-Cookie token mới không bao giờ tới trình duyệt.
// Request chạy tiếp và giữ lock tới khi xong: response về muộn thì trình duyệt vẫn lưu cookie mới (mất giữa đường thì như mạng
// đứt, không cứu được). Chỉ hủy ở hạn an toàn này để lock không bị giữ mãi nếu chính Next treo; rewrite của Next đã tự cắt
// request tới API ở 30s (proxyTimeout).
const REFRESH_ABORT_MS = 60_000;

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
  // Request /refresh gần nhất của tab, còn chạy dù người gọi đã thôi chờ. Lần thử sau chờ nó xong chứ không gửi song song
  // (cookie có thể đã bị nó xoay). Web Locks cũng chặn việc này, biến này giữ bảo đảm trong tab khi không có Web Locks
  // (trình duyệt cũ, trang không chạy HTTPS / localhost).
  let pending: Promise<Attempt> | null = null;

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
        signal: AbortSignal.timeout(REFRESH_ABORT_MS),
      });
    } catch {
      return NO_ANSWER;
    }
    // 401: refresh token thiếu / hết hạn / bị thu hồi (API đã xóa cookie). 403: CSRF hoặc tài khoản bị khóa.
    if (response.status === 401 || response.status === 403) return { result: "signed-out", retryAfter: null };
    if (response.status === 409) return { result: "superseded", retryAfter: null };
    // 500 / 502 / 504 thường do proxy / gateway (Next, LB) mất kết nối tới API: API có thể đã xoay, coi như không trả lời.
    if (response.status >= 500 && response.status !== 503) return NO_ANSWER;
    // 503 (lỗi hạ tầng trong Rotate, transaction rollback) / 429 / 4xx khác: API trả lời mà không xoay, gửi lại an toàn.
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

  // Web Locks: chỉ một tab gọi /refresh tại một thời điểm, lock giữ tới khi request xong hẳn (kể cả khi người gọi đã thôi
  // chờ). Refresh token dùng một lần, nên tab vào lock sau gửi cookie MỚI (trình duyệt đã lưu từ lần xoay trước) chứ không
  // phải cookie cũ. Chờ lock quá REFRESH_WAIT_MS thì bỏ (reject), chưa gửi gì. Không có lock (trình duyệt cũ, trang không
  // HTTPS) thì hai tab có thể gửi cùng cookie: API chỉ chịu trong 10 giây (409, thử lại sau 200ms), quá hạn đó là reuse.
  async function underLock<T>(task: () => Promise<T>): Promise<T> {
    if (typeof navigator === "undefined" || !navigator.locks) return task();
    return navigator.locks.request(lockName, { signal: AbortSignal.timeout(REFRESH_WAIT_MS) }, task);
  }

  // Một lần thử, người gọi chờ tối đa REFRESH_WAIT_MS. Quá hạn thì nhận NO_ANSWER, còn request (và lock) vẫn chạy tiếp.
  async function attemptOnce(): Promise<Attempt> {
    const previous = pending?.then(() => true) ?? Promise.resolve(true);
    if (!(await settleWithin(previous, REFRESH_WAIT_MS, false))) return NO_ANSWER;
    const sent = underLock(attemptRefresh).catch(() => NO_ANSWER);
    const tracked = sent.finally(() => {
      if (pending === tracked) pending = null;
    });
    pending = tracked;
    return settleWithin(sent, REFRESH_WAIT_MS, NO_ANSWER);
  }

  async function runRefresh(): Promise<RefreshResult> {
    const startedIn = generation;
    for (let attempt = 0; ; attempt++) {
      // Mỗi lần thử tự lấy lock riêng để thời gian chờ lùi không giữ lock của các tab khác.
      const { result, retryAfter, accessToken } = await attemptOnce();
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
      // Không có trả lời: dừng, không gửi lại cookie đang có (xem NO_ANSWER). Phiên vẫn giữ.
      if (result === "no-answer") return "unavailable";
      // Hết lượt: còn lại là lỗi tạm API đã trả lời (503 / 429) hoặc 409 lặp lại, phiên vẫn giữ.
      if (attempt + 1 >= MAX_REFRESH_ATTEMPTS) return "unavailable";
      await sleep(result === "superseded" ? SUPERSEDED_RETRY_MS : retryDelayMs(attempt, retryAfter));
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
