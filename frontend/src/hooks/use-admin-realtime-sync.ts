"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef } from "react";

import { useRealtimeEvent } from "@/hooks/use-realtime-event";
import { UNSEEN_COUNT_QUERY_KEY } from "@/lib/admin-applications";

const RESYNC_JITTER_MS = 2_000;

// Đồng bộ dữ liệu quản trị theo sự kiện realtime (khung ban đầu). Polling 30s của badge vẫn là đường dự phòng.
export function useAdminRealtimeSync() {
  const queryClient = useQueryClient();
  const timers = useRef(new Set<ReturnType<typeof setTimeout>>());

  // Điểm mở rộng: chat nội bộ #51/#52 (useRealtimeEvent("chat.message.created", ...) -> invalidate luồng / số chưa đọc),
  // digest #53 (sự kiện digest -> invalidate thống kê). Mỗi loại mới chỉ cần thêm một dòng ở đây.
  const invalidateAll = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: UNSEEN_COUNT_QUERY_KEY });
  }, [queryClient]);

  // resync / reconnected: trễ ngẫu nhiên 0-2s để nhiều tab không cùng dội API ngay khi gateway hồi phục.
  const invalidateSoon = useCallback(() => {
    const timer = setTimeout(() => {
      timers.current.delete(timer);
      invalidateAll();
    }, Math.random() * RESYNC_JITTER_MS);
    timers.current.add(timer);
  }, [invalidateAll]);
  useRealtimeEvent("resync", invalidateSoon);
  useRealtimeEvent("reconnected", invalidateSoon);

  useEffect(() => {
    const pending = timers.current;
    return () => {
      for (const timer of pending) clearTimeout(timer);
      pending.clear();
    };
  }, []);
}
