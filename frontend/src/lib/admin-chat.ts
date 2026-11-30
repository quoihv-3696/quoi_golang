import { api, ApiError, apiRequest } from "@/lib/api-client";
import type { components } from "@/lib/api-types";

// Chat nội bộ giữa cán bộ (issue #52): khóa query, hàm gọi API, thông báo lỗi theo mã HTTP.

export type ChatThread = components["schemas"]["dto.ChatThreadResponse"];
export type ChatThreadRef = components["schemas"]["dto.ChatThreadRef"];
export type ChatMessage = components["schemas"]["dto.ChatMessageResponse"];
export type ChatContact = components["schemas"]["dto.ChatContactResponse"];
export type ChatMessagePage = { messages: ChatMessage[]; hasMore: boolean };
export type ChatThreadPage = { threads: ChatThread[]; page: number; total: number; size: number };

export const THREAD_PAGE_SIZE = 30;
export const MESSAGE_PAGE_SIZE = 50;

// Mọi query chat nằm dưới khóa này. Tin nhắn (infinite query) không invalidate mà làm mới trang mới nhất rồi ghép
// (chat-message-cache.ts); các query khác invalidate bình thường.
export const CHAT_QUERY_KEY = ["admin", "chat"] as const;
export const CHAT_THREADS_KEY = [...CHAT_QUERY_KEY, "threads"] as const;
export const CHAT_MESSAGES_PREFIX = [...CHAT_QUERY_KEY, "messages"] as const;
export const chatMessagesKey = (threadId: number) => [...CHAT_MESSAGES_PREFIX, threadId] as const;
export const CHAT_UNREAD_KEY = [...CHAT_QUERY_KEY, "unread-count"] as const;
export const chatContactsKey = (q: string) => [...CHAT_QUERY_KEY, "contacts", q] as const;
// Thông tin thread vừa mở (chưa có tin nên chưa nằm trong danh sách): chỉ được ghi bằng setQueryData, không tự tải.
export const chatThreadRefKey = (threadId: number) => [...CHAT_QUERY_KEY, "thread-ref", threadId] as const;

export const NO_ACCESS_MESSAGE = "Bạn không còn quyền xem cuộc trò chuyện này.";

export const isNoAccess = (err: unknown) => err instanceof ApiError && err.status === 404;

export async function fetchChatThreads(page: number): Promise<ChatThreadPage> {
  const data = await apiRequest(
    () => api.GET("/admin/chat/threads", { params: { query: { page, size: THREAD_PAGE_SIZE } } }),
    "Không tải được danh sách trò chuyện.",
  );
  return {
    threads: data.data ?? [],
    page: data.meta?.page ?? page,
    size: data.meta?.size ?? THREAD_PAGE_SIZE,
    total: data.meta?.total ?? 0,
  };
}

// API trả mới nhất trước; beforeId là id nhỏ nhất đã nhận (keyset).
export async function fetchChatMessages(threadId: number, beforeId?: number): Promise<ChatMessagePage> {
  const data = await apiRequest(
    () =>
      api.GET("/admin/chat/threads/{id}/messages", {
        params: { path: { id: threadId }, query: { before_id: beforeId, limit: MESSAGE_PAGE_SIZE } },
      }),
    "Không tải được tin nhắn.",
  );
  return { messages: data.data ?? [], hasMore: data.has_more === true };
}

// 429 mang theo số giây chờ lấy từ header Retry-After.
export class ChatRateLimitError extends ApiError {
  constructor(
    message: string,
    readonly retryAfter: number,
  ) {
    super(message, {}, 429);
  }
}

export async function sendChatMessage(threadId: number, body: string): Promise<ChatMessage> {
  let retryAfter = 0;
  try {
    return await apiRequest(async () => {
      const result = await api.POST("/admin/chat/threads/{id}/messages", {
        params: { path: { id: threadId } },
        body: { body },
      });
      retryAfter = Number(result.response.headers.get("Retry-After")) || 0;
      return result;
    }, "Chưa gửi được tin nhắn, vui lòng thử lại.");
  } catch (err) {
    if (err instanceof ApiError && err.status === 429) throw new ChatRateLimitError(err.message, retryAfter);
    throw err;
  }
}

// Thông báo dưới ô soạn theo mã lỗi: 422 dùng thông báo của trường body, 429 báo số giây, 404 mất quyền.
export function sendErrorMessage(err: unknown): string {
  if (err instanceof ChatRateLimitError) {
    return err.retryAfter > 0
      ? `Gửi quá nhanh, thử lại sau ${err.retryAfter} giây.`
      : "Gửi quá nhanh, vui lòng thử lại sau ít giây.";
  }
  if (isNoAccess(err)) return NO_ACCESS_MESSAGE;
  if (err instanceof ApiError && err.status === 422) return err.fields.body ?? err.message;
  return err instanceof Error ? err.message : "Chưa gửi được tin nhắn, vui lòng thử lại.";
}

export async function markChatRead(threadId: number, lastReadMessageId: number): Promise<void> {
  await apiRequest(
    () =>
      api.PUT("/admin/chat/threads/{id}/read", {
        params: { path: { id: threadId } },
        body: { last_read_message_id: lastReadMessageId },
      }),
    "Chưa đánh dấu được đã đọc.",
  );
}

export function openDirectThread(staffAccountId: number): Promise<ChatThreadRef> {
  return apiRequest(
    () => api.POST("/admin/chat/threads/direct", { body: { staff_account_id: staffAccountId } }),
    "Chưa mở được cuộc trò chuyện.",
  );
}

export function openApplicationThread(applicationId: number): Promise<ChatThreadRef> {
  return apiRequest(
    () => api.POST("/admin/applications/{id}/chat-thread", { params: { path: { id: applicationId } } }),
    "Chưa mở được trao đổi nội bộ.",
  );
}

export async function fetchChatUnreadCount(): Promise<number> {
  const data = await apiRequest(() => api.GET("/admin/chat/unread-count"), "Không tải được số tin chưa đọc.");
  return data.total ?? 0;
}

export async function fetchChatContacts(q: string): Promise<ChatContact[]> {
  const data = await apiRequest(
    () => api.GET("/admin/chat/contacts", { params: { query: { q: q || undefined } } }),
    "Không tải được danh bạ.",
  );
  return data.data ?? [];
}

// Tên hiển thị của thread: đối phương (1-1) hoặc mã hồ sơ.
export function threadTitle(t: Pick<ChatThreadRef, "kind" | "peer" | "application_code">): string {
  if (t.kind === "application") return `Hồ sơ ${t.application_code ?? ""}`.trim();
  return t.peer?.full_name ?? "Cuộc trò chuyện";
}
