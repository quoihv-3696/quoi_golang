"use client";

import { MessagesSquare } from "lucide-react";
import { useSearchParams } from "next/navigation";

import { ChatConversation } from "@/components/chat/chat-conversation";
import { ChatNewDirectDialog } from "@/components/chat/chat-new-direct-dialog";
import { ChatThreadHeader } from "@/components/chat/chat-thread-header";
import { ChatThreadList } from "@/components/chat/chat-thread-list";
import { EmptyState } from "@/components/empty-state";
import { cn } from "@/lib/utils";

// Id dương trên URL; "abc", "0", "1.5" coi như chưa chọn thread nào.
function parseThreadId(raw: string | null): number | undefined {
  const n = Number(raw);
  return raw && Number.isInteger(n) && n > 0 ? n : undefined;
}

// Tin nhắn nội bộ. Desktop: danh sách | khung trò chuyện. Mobile: một cột, ?thread=<id> chuyển từ danh sách sang khung.
export default function MessagesPage() {
  const threadId = parseThreadId(useSearchParams().get("thread"));

  return (
    <div className="bg-card flex h-[calc(100svh-5.5rem)] min-h-96 overflow-hidden rounded-xl border">
      <aside className={cn("w-full flex-col border-r md:flex md:w-80 md:shrink-0", threadId ? "hidden" : "flex")}>
        <div className="flex items-center justify-between gap-2 border-b px-3 py-2">
          <h2 className="font-medium">Cuộc trò chuyện</h2>
          <ChatNewDirectDialog />
        </div>
        <ChatThreadList activeId={threadId} />
      </aside>
      <section className={cn("min-w-0 flex-1 flex-col md:flex", threadId ? "flex" : "hidden")}>
        {threadId ? (
          <>
            <ChatThreadHeader threadId={threadId} />
            <ChatConversation key={threadId} threadId={threadId} />
          </>
        ) : (
          <div className="flex flex-1 items-center justify-center p-4">
            <EmptyState
              icon={MessagesSquare}
              title="Chọn một cuộc trò chuyện"
              description="Hoặc bấm “Nhắn tin” để bắt đầu."
              compact
            />
          </div>
        )}
      </section>
    </div>
  );
}
