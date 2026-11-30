"use client";

import { useMutation } from "@tanstack/react-query";
import { ShieldAlert } from "lucide-react";
import { useEffect, useRef } from "react";

import { ChatConversation } from "@/components/chat/chat-conversation";
import { EmptyState } from "@/components/empty-state";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { isNoAccess, openApplicationThread } from "@/lib/admin-chat";

// Panel "Trao đổi nội bộ" trong chi tiết hồ sơ: lấy hoặc tạo thread của hồ sơ rồi dùng chung khung trò chuyện.
// Mở thread là POST (có ghi DB) nên dùng mutation, đúng MỘT lần cho mỗi hồ sơ: refetch / focus / resync không POST lại.
export function ApplicationChatPanel({ applicationId }: { applicationId: number }) {
  const open = useMutation({ mutationFn: openApplicationThread });
  const { mutate } = open;
  const opened = useRef<number>(undefined); // chặn StrictMode chạy effect hai lần ở dev

  useEffect(() => {
    if (opened.current === applicationId) return;
    opened.current = applicationId;
    mutate(applicationId);
  }, [applicationId, mutate]);

  return (
    <section aria-labelledby="application-chat-title" className="flex flex-col gap-2">
      <h2 id="application-chat-title" className="text-lg font-semibold">
        Trao đổi nội bộ
      </h2>
      <div className="bg-card flex h-[28rem] flex-col overflow-hidden rounded-xl border">
        {(open.isIdle || open.isPending) && <Skeleton className="m-3 flex-1" aria-label="Đang tải trao đổi" />}
        {open.error && isNoAccess(open.error) && (
          <div className="flex flex-1 items-center justify-center p-4">
            <EmptyState icon={ShieldAlert} title="Bạn không có quyền trao đổi về hồ sơ này." compact />
          </div>
        )}
        {open.error && !isNoAccess(open.error) && (
          <div className="flex flex-1 flex-col items-center justify-center gap-2 p-4">
            <p className="text-destructive text-sm">{open.error.message}</p>
            <Button variant="outline" onClick={() => mutate(applicationId)}>
              Thử lại
            </Button>
          </div>
        )}
        {open.data?.id && <ChatConversation threadId={open.data.id} />}
      </div>
    </section>
  );
}
