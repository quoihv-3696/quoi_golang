"use client";

import { useQuery } from "@tanstack/react-query";
import { ShieldAlert } from "lucide-react";

import { ChatConversation } from "@/components/chat/chat-conversation";
import { EmptyState } from "@/components/empty-state";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { chatApplicationThreadKey, isNoAccess, openApplicationThread } from "@/lib/admin-chat";

// Panel "Trao đổi nội bộ" trong chi tiết hồ sơ: lấy hoặc tạo thread của hồ sơ rồi dùng chung khung trò chuyện.
export function ApplicationChatPanel({ applicationId }: { applicationId: number }) {
  const thread = useQuery({
    queryKey: chatApplicationThreadKey(applicationId),
    queryFn: () => openApplicationThread(applicationId),
    staleTime: Infinity, // id thread không đổi; tin nhắn do ChatConversation tự cập nhật
    retry: false,
  });

  return (
    <section aria-labelledby="application-chat-title" className="flex flex-col gap-2">
      <h2 id="application-chat-title" className="text-lg font-semibold">
        Trao đổi nội bộ
      </h2>
      <div className="bg-card flex h-[28rem] flex-col overflow-hidden rounded-xl border">
        {thread.isPending && <Skeleton className="m-3 flex-1" aria-label="Đang tải trao đổi" />}
        {thread.error && isNoAccess(thread.error) && (
          <div className="flex flex-1 items-center justify-center p-4">
            <EmptyState icon={ShieldAlert} title="Bạn không có quyền trao đổi về hồ sơ này." compact />
          </div>
        )}
        {thread.error && !isNoAccess(thread.error) && (
          <div className="flex flex-1 flex-col items-center justify-center gap-2 p-4">
            <p className="text-destructive text-sm">{thread.error.message}</p>
            <Button variant="outline" onClick={() => void thread.refetch()}>
              Thử lại
            </Button>
          </div>
        )}
        {thread.data?.id && <ChatConversation threadId={thread.data.id} />}
      </div>
    </section>
  );
}
