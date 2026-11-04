"use client";

import { useQuery } from "@tanstack/react-query";

import { fetchUnseenCount, UNSEEN_COUNT_QUERY_KEY } from "@/lib/admin-applications";

const REFETCH_MS = 30_000;

// Số hồ sơ mới chưa xem cho badge ở sidebar. Lỗi (mạng, 5xx) chỉ làm badge ẩn, không chặn giao diện.
export function useUnseenApplicationCount() {
  return useQuery({
    queryKey: UNSEEN_COUNT_QUERY_KEY,
    queryFn: fetchUnseenCount,
    retry: false,
    refetchInterval: REFETCH_MS, // mặc định không chạy khi tab ẩn
    refetchOnWindowFocus: "always",
  });
}
