"use client";

import { useQuery } from "@tanstack/react-query";

import { CHAT_UNREAD_KEY, fetchChatUnreadCount } from "@/lib/admin-chat";

const REFETCH_MS = 60_000;

// Tổng tin chưa đọc cho badge "Tin nhắn". Realtime cập nhật ngay; poll 60s chỉ là dự phòng. Lỗi thì badge ẩn.
export function useChatUnreadCount() {
  return useQuery({
    queryKey: CHAT_UNREAD_KEY,
    queryFn: fetchChatUnreadCount,
    retry: false,
    refetchInterval: REFETCH_MS, // mặc định không chạy khi tab ẩn
    refetchOnWindowFocus: "always",
  });
}
