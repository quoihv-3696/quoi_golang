"use client";

import { useInfiniteQuery } from "@tanstack/react-query";

import { CHAT_THREADS_KEY, fetchChatThreads } from "@/lib/admin-chat";

// Thread của tôi theo trang; danh sách và tiêu đề khung trò chuyện dùng chung một query nên không tải thừa.
export function useChatThreads() {
  return useInfiniteQuery({
    queryKey: CHAT_THREADS_KEY,
    queryFn: ({ pageParam }) => fetchChatThreads(pageParam),
    initialPageParam: 1,
    getNextPageParam: (last) => (last.page * last.size < last.total ? last.page + 1 : undefined),
  });
}
