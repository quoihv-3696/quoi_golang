"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef } from "react";

import { useCurrentCitizen } from "@/hooks/use-current-citizen";
import { useRealtimeEvent } from "@/hooks/use-realtime-event";
import { notificationListPrefix, unreadCountKey } from "@/lib/citizen-notifications";

const RESYNC_JITTER_MS = 2_000;

// Đồng bộ dữ liệu công dân theo sự kiện realtime. Polling 60s của chuông vẫn là đường dự phòng.
export function useCitizenRealtimeSync() {
  const queryClient = useQueryClient();
  const citizenId = useCurrentCitizen().citizen?.id;
  const timers = useRef(new Set<ReturnType<typeof setTimeout>>());

  const invalidateNotifications = useCallback(() => {
    if (citizenId === undefined) return;
    void queryClient.invalidateQueries({ queryKey: unreadCountKey(citizenId) });
    void queryClient.invalidateQueries({ queryKey: notificationListPrefix(citizenId) });
  }, [queryClient, citizenId]);

  // Điểm mở rộng #51/#52: thêm useRealtimeEvent("chat.message.created", ...) ở đây (invalidate danh sách / luồng chat).
  useRealtimeEvent("notification.created", invalidateNotifications);

  // resync / reconnected: trễ ngẫu nhiên 0-2s để nhiều tab không cùng dội API ngay khi gateway hồi phục.
  const invalidateSoon = useCallback(() => {
    const timer = setTimeout(() => {
      timers.current.delete(timer);
      invalidateNotifications();
    }, Math.random() * RESYNC_JITTER_MS);
    timers.current.add(timer);
  }, [invalidateNotifications]);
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
