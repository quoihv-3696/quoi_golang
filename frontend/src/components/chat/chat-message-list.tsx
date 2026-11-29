"use client";

import { useLayoutEffect, useRef } from "react";

import { ChatMessageItem } from "@/components/chat/chat-message-item";
import { Button } from "@/components/ui/button";
import type { ChatMessage } from "@/lib/admin-chat";

const NEAR_EDGE_PX = 80;

type Props = {
  threadId: number;
  messages: ChatMessage[]; // cũ -> mới
  currentUserId: number;
  hasOlder: boolean;
  loadingOlder: boolean;
  olderError?: string; // lỗi tải trang tin cũ hơn (nếu có)
  onLoadOlder: () => void;
};

// Danh sách tin cuộn được. Mở thread: nhảy xuống cuối. Tin mới: tự xuống cuối nếu đang ở gần cuối hoặc là tin của mình.
// Cuộn lên gần đầu: tải tin cũ hơn và giữ nguyên vị trí đang đọc (bù chênh lệch scrollHeight trong useLayoutEffect,
// sau khi DOM đã cập nhật). Tắt scroll anchoring của trình duyệt để chỉ có một phép bù, tránh nhảy đôi.
export function ChatMessageList({
  threadId,
  messages,
  currentUserId,
  hasOlder,
  loadingOlder,
  olderError,
  onLoadOlder,
}: Props) {
  const box = useRef<HTMLDivElement>(null);
  const prev = useRef({ thread: 0, firstId: 0, lastId: 0, height: 0 });

  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const p = prev.current;
    const firstId = messages[0]?.id ?? 0;
    const last = messages.at(-1);
    const lastId = last?.id ?? 0;
    if (p.thread !== threadId) {
      el.scrollTop = el.scrollHeight;
    } else if (firstId !== p.firstId && lastId === p.lastId) {
      el.scrollTop += el.scrollHeight - p.height; // vừa chèn tin cũ lên đầu
    } else if (lastId !== p.lastId) {
      const nearBottom = p.height - el.scrollTop - el.clientHeight < NEAR_EDGE_PX;
      if (nearBottom || last?.sender_id === currentUserId) el.scrollTop = el.scrollHeight;
    }
    prev.current = { thread: threadId, firstId, lastId, height: el.scrollHeight };
  }, [messages, threadId, currentUserId]);

  function onScroll() {
    const el = box.current;
    if (el && el.scrollTop < NEAR_EDGE_PX && hasOlder && !loadingOlder) onLoadOlder();
  }

  return (
    <div
      ref={box}
      onScroll={onScroll}
      data-chat-scroll
      className="flex min-h-0 flex-1 [overflow-anchor:none] flex-col overflow-y-auto p-3"
      tabIndex={0}
    >
      {olderError && (
        <p role="alert" className="text-destructive mb-1 text-center text-xs">
          Không tải được tin cũ hơn: {olderError}
        </p>
      )}
      {hasOlder && (
        <Button variant="ghost" size="sm" className="mb-2 self-center" onClick={onLoadOlder} disabled={loadingOlder}>
          {loadingOlder ? "Đang tải…" : olderError ? "Thử lại" : "Tải tin cũ hơn"}
        </Button>
      )}
      <ul className="mt-auto flex flex-col gap-3">
        {messages.map((m) => (
          <ChatMessageItem key={m.id} message={m} mine={m.sender_id === currentUserId} />
        ))}
      </ul>
    </div>
  );
}
