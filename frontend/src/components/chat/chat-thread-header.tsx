"use client";

import { useQuery } from "@tanstack/react-query";
import { ArrowLeft } from "lucide-react";
import Link from "next/link";

import { buttonVariants } from "@/components/ui/button";
import { useChatThreads } from "@/hooks/use-chat-threads";
import { chatThreadRefKey, type ChatThreadRef, threadTitle } from "@/lib/admin-chat";
import { ADMIN_MESSAGES, adminApplicationPath } from "@/lib/admin-paths";

// Đầu khung trò chuyện: nút quay lại (chỉ mobile), tên đối phương / mã hồ sơ (kèm liên kết tới hồ sơ). Thông tin thread lấy
// từ danh sách; thread vừa mở chưa có tin thì lấy từ bản đã lưu khi mở.
export function ChatThreadHeader({ threadId }: { threadId: number }) {
  const list = useChatThreads();
  const saved = useQuery<ChatThreadRef>({ queryKey: chatThreadRefKey(threadId), enabled: false, staleTime: Infinity });
  const thread = list.data?.pages.flatMap((p) => p.threads).find((t) => t.id === threadId) ?? saved.data;
  const appId = thread?.kind === "application" ? thread.application_id : null;

  return (
    <div className="flex items-center gap-2 border-b px-3 py-2">
      <Link
        href={ADMIN_MESSAGES}
        aria-label="Quay lại danh sách"
        className={buttonVariants({ variant: "ghost", size: "icon-sm", className: "md:hidden" })}
      >
        <ArrowLeft />
      </Link>
      <h2 className="min-w-0 flex-1 truncate font-medium">{thread ? threadTitle(thread) : "Cuộc trò chuyện"}</h2>
      {appId && (
        <Link href={adminApplicationPath(appId)} className={buttonVariants({ variant: "outline", size: "sm" })}>
          Xem hồ sơ
        </Link>
      )}
    </div>
  );
}
