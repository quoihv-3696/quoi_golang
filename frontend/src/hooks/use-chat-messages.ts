"use client";

import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useRef } from "react";

import {
  CHAT_THREADS_KEY,
  CHAT_UNREAD_KEY,
  type ChatMessage,
  chatMessagesKey,
  fetchChatMessages,
  markChatRead,
} from "@/lib/admin-chat";

// Tin của một thread, tải ngược: trang đầu là tin mới nhất, fetchNextPage lấy tin cũ hơn (before_id = id nhỏ nhất đã có).
// `messages` đã đảo về cũ -> mới để hiển thị. Tin realtime được ghép vào trang 0 (chat-message-cache) nên trang 0 có thể dài hơn 50; con trỏ trang cũ vẫn là id nhỏ nhất của trang cuối.
export function useChatMessages(threadId: number) {
  const query = useInfiniteQuery({
    queryKey: chatMessagesKey(threadId),
    queryFn: ({ pageParam }) => fetchChatMessages(threadId, pageParam),
    initialPageParam: undefined as number | undefined,
    getNextPageParam: (last) => {
      const oldest = last.messages.at(-1)?.id;
      return last.hasMore && oldest ? oldest : undefined;
    },
    retry: false,
  });
  const messages = useMemo(() => {
    const seen = new Set<number>();
    const list: ChatMessage[] = [];
    for (const page of query.data?.pages ?? []) {
      for (const m of page.messages) {
        if (m.id === undefined || seen.has(m.id)) continue;
        seen.add(m.id);
        list.push(m);
      }
    }
    return list.reverse();
  }, [query.data]);
  return { query, messages };
}

// Đánh dấu đã đọc tới tin mới nhất khi mở thread và mỗi khi có tin mới lúc đang mở (server chỉ tăng mốc, kẹp theo tin
// mới nhất). Tab đang ẩn thì chờ tới khi hiện lại. Lỗi bỏ qua: lần tin mới kế tiếp sẽ thử lại.
export function useMarkThreadRead(threadId: number, newestId: number | undefined) {
  const queryClient = useQueryClient();
  const sent = useRef<{ thread: number; id: number }>({ thread: 0, id: 0 });

  useEffect(() => {
    if (!newestId) return;
    function mark() {
      if (sent.current.thread === threadId && sent.current.id >= newestId!) return;
      sent.current = { thread: threadId, id: newestId! };
      markChatRead(threadId, newestId!)
        .then(() =>
          Promise.all([
            queryClient.invalidateQueries({ queryKey: CHAT_THREADS_KEY }),
            queryClient.invalidateQueries({ queryKey: CHAT_UNREAD_KEY }),
          ]),
        )
        .catch(() => {
          sent.current = { thread: 0, id: 0 };
        });
    }
    if (!document.hidden) {
      mark();
      return;
    }
    document.addEventListener("visibilitychange", mark, { once: true });
    return () => document.removeEventListener("visibilitychange", mark);
  }, [threadId, newestId, queryClient]);
}
