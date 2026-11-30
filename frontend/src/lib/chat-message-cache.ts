import type { InfiniteData, QueryClient } from "@tanstack/react-query";

import {
  CHAT_MESSAGES_PREFIX,
  type ChatMessage,
  type ChatMessagePage,
  chatMessagesKey,
  fetchChatMessages,
  isNoAccess,
} from "@/lib/admin-chat";

// Cập nhật cache tin nhắn (infinite query, trang 0 = mới nhất) mà không invalidate: invalidate sẽ tải lại MỌI trang đã
// mở, người cuộn ngược N trang sẽ tốn N request cho mỗi tin mới. Ở đây chỉ tải đúng một trang mới nhất rồi ghép vào trang 0.

type MessagesData = InfiniteData<ChatMessagePage, number | undefined>;

// Gộp tin mới vào trang 0: bỏ trùng theo id, giữ thứ tự mới -> cũ; các trang cũ và pageParams giữ nguyên.
function mergeIntoFirstPage(data: MessagesData, incoming: ChatMessagePage): MessagesData {
  const [first, ...rest] = data.pages;
  if (!first) return { ...data, pages: [incoming] };
  const byId = new Map<number, ChatMessage>();
  for (const m of [...first.messages, ...incoming.messages]) if (m.id !== undefined) byId.set(m.id, m);
  const messages = [...byId.values()].sort((a, b) => b.id! - a.id!);
  // Tin cũ nhất của trang 0 lùi xa hơn trước đây (trang tải về phủ rộng hơn) thì "còn cũ hơn" theo trang tải về.
  const oldestBefore = first.messages.at(-1)?.id ?? Infinity;
  const oldestNow = messages.at(-1)?.id ?? Infinity;
  const hasMore = oldestNow < oldestBefore ? incoming.hasMore : first.hasMore;
  return { ...data, pages: [{ messages, hasMore }, ...rest] };
}

// Trang tải về không nối được với cache: còn tin cũ hơn mà tin cũ nhất của nó vẫn mới hơn tin mới nhất đang giữ (hở).
function hasGap(data: MessagesData, fetched: ChatMessagePage): boolean {
  if (!fetched.hasMore) return false;
  const newestCached = data.pages[0]?.messages[0]?.id;
  const oldestFetched = fetched.messages.at(-1)?.id;
  if (oldestFetched === undefined) return false;
  return newestCached === undefined || oldestFetched > newestCached;
}

async function refreshOnce(queryClient: QueryClient, threadId: number): Promise<void> {
  const key = chatMessagesKey(threadId);
  const cached = queryClient.getQueryData<MessagesData>(key);
  if (!cached) {
    // Chưa có dữ liệu: không ai xem thì bỏ để lần mở sau chỉ tải một trang; đang xem (đang tải lần đầu / đã lỗi) thì
    // invalidate để tải lại bản mới (một trang, hủy lượt tải dở).
    const query = queryClient.getQueryCache().find({ queryKey: key, exact: true });
    if (!query) return;
    if (query.getObserversCount() === 0) queryClient.removeQueries({ queryKey: key, exact: true });
    else await queryClient.invalidateQueries({ queryKey: key, exact: true });
    return;
  }
  let fetched: ChatMessagePage;
  try {
    fetched = await fetchChatMessages(threadId);
  } catch (err) {
    // Mất quyền (404): reset để hiện màn không có quyền. Lỗi tạm thời khác: giữ nguyên dữ liệu, sự kiện sau sẽ thử lại.
    if (isNoAccess(err)) await queryClient.resetQueries({ queryKey: key, exact: true });
    return;
  }
  queryClient.setQueryData<MessagesData>(key, (old) => {
    if (!old) return old; // cache bị xóa trong lúc chờ: lần mở sau tự tải
    // Hở: trang vừa tải chính là trang đầu đúng; bỏ các trang cũ (hiếm) nhưng vẫn giữ dữ liệu trên màn hình.
    if (hasGap(old, fetched)) return { pages: [fetched], pageParams: [old.pageParams[0]] };
    return mergeIntoFirstPage(old, fetched);
  });
}

// Mỗi thread chỉ một lượt tải tại một thời điểm; sự kiện đến lúc đang tải thì gộp thành đúng một lượt chạy lại.
const running = new WeakMap<QueryClient, Map<number, { again: boolean }>>();

// Làm mới tin mới nhất của thread mà không bao giờ làm trống cuộc trò chuyện đang mở (giữ nháp, vị trí cuộn, trang cũ).
export async function refreshNewestMessages(queryClient: QueryClient, threadId: number): Promise<void> {
  let perClient = running.get(queryClient);
  if (!perClient) running.set(queryClient, (perClient = new Map()));
  const state = perClient.get(threadId);
  if (state) {
    state.again = true;
    return;
  }
  const mine = { again: false };
  perClient.set(threadId, mine);
  try {
    do {
      mine.again = false;
      await refreshOnce(queryClient, threadId);
    } while (mine.again);
  } finally {
    perClient.delete(threadId);
  }
}

// resync / reconnected: query tin nhắn đang mở thì làm mới trang mới nhất (một request mỗi thread); không ai xem thì bỏ.
export function resyncMessageQueries(queryClient: QueryClient): void {
  for (const query of queryClient.getQueryCache().findAll({ queryKey: CHAT_MESSAGES_PREFIX })) {
    if (query.isActive()) {
      void refreshNewestMessages(queryClient, query.queryKey[CHAT_MESSAGES_PREFIX.length] as number);
    } else {
      queryClient.removeQueries({ queryKey: query.queryKey, exact: true });
    }
  }
}

// Tin của chính mình (kết quả POST /messages): chèn vào đầu trang 0, không gọi API.
export function insertOwnMessage(queryClient: QueryClient, threadId: number, message: ChatMessage): void {
  if (message.id === undefined) return;
  queryClient.setQueryData<MessagesData>(chatMessagesKey(threadId), (old) =>
    old ? mergeIntoFirstPage(old, { messages: [message], hasMore: false }) : old,
  );
}
