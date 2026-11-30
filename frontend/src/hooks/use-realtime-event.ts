"use client";

import { useContext, useEffect, useRef } from "react";

import { RealtimeContext } from "@/components/realtime-provider";
import type { RealtimeEventType, RealtimeHandler } from "@/lib/realtime-event-bus";

// Nghe một loại sự kiện realtime trong suốt vòng đời component. handler có thể đổi mỗi lần render (đọc qua ref) mà không
// hủy / đăng ký lại. Realtime tắt (không cấu hình URL, chưa đăng nhập) thì không có gì xảy ra.
export function useRealtimeEvent<T extends RealtimeEventType>(type: T, handler: RealtimeHandler<T>) {
  const { subscribe } = useContext(RealtimeContext);
  const handlerRef = useRef(handler);
  useEffect(() => {
    handlerRef.current = handler;
  });
  useEffect(() => subscribe(type, (data) => handlerRef.current(data)), [subscribe, type]);
}
