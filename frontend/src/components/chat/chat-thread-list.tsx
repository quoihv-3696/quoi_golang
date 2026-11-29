"use client";

import { FileText, User } from "lucide-react";
import Link from "next/link";

import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useChatThreads } from "@/hooks/use-chat-threads";
import { formatDateTimeMinute } from "@/lib/activity-logs";
import { adminMessagesPath } from "@/lib/admin-paths";
import { type ChatThread, threadTitle } from "@/lib/admin-chat";
import { cn } from "@/lib/utils";

function ThreadRow({ thread, active }: { thread: ChatThread; active: boolean }) {
  const unread = thread.unread_count ?? 0;
  const Icon = thread.kind === "application" ? FileText : User;
  return (
    <li>
      <Link
        href={adminMessagesPath(thread.id)}
        aria-current={active ? "true" : undefined}
        className={cn("hover:bg-muted flex gap-3 border-b px-3 py-3 text-sm", active && "bg-muted")}
      >
        <Icon className="text-muted-foreground mt-0.5 size-4 shrink-0" aria-hidden />
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <div className="flex items-baseline justify-between gap-2">
            <span className={cn("truncate", unread > 0 ? "font-semibold" : "font-medium")}>{threadTitle(thread)}</span>
            <time className="text-muted-foreground shrink-0 text-xs" dateTime={thread.last_message?.created_at}>
              {formatDateTimeMinute(thread.last_message?.created_at)}
            </time>
          </div>
          <div className="flex items-center justify-between gap-2">
            <span className="text-muted-foreground truncate">{thread.last_message?.body}</span>
            {unread > 0 && (
              <span
                className="bg-primary text-primary-foreground shrink-0 rounded-full px-1.5 text-xs"
                aria-label={`${unread} tin chưa đọc`}
              >
                {unread > 9 ? "9+" : unread}
              </span>
            )}
          </div>
        </div>
      </Link>
    </li>
  );
}

// Danh sách thread của tôi (chỉ thread đã có tin), mới nhất trước, tải thêm theo trang.
export function ChatThreadList({ activeId }: { activeId?: number }) {
  const query = useChatThreads();
  // Thread có thể nhảy trang khi refetch: lọc trùng id để không lặp key.
  const threads = [...new Map((query.data?.pages.flatMap((p) => p.threads) ?? []).map((t) => [t.id, t])).values()];

  if (query.isPending) return <Skeleton className="m-3 h-40" aria-label="Đang tải danh sách" />;
  if (query.error && !query.data) {
    return (
      <div className="flex flex-col items-start gap-2 p-3">
        <p className="text-destructive text-sm">{query.error.message}</p>
        <Button variant="outline" size="sm" onClick={() => void query.refetch()}>
          Thử lại
        </Button>
      </div>
    );
  }
  if (threads.length === 0) {
    return <p className="text-muted-foreground p-4 text-center text-sm">Chưa có cuộc trò chuyện nào.</p>;
  }
  return (
    <div className="min-h-0 flex-1 overflow-y-auto">
      <ul>
        {threads.map((t) => (
          <ThreadRow key={t.id} thread={t} active={t.id === activeId} />
        ))}
      </ul>
      {query.hasNextPage && (
        <Button
          variant="ghost"
          size="sm"
          className="m-2"
          onClick={() => void query.fetchNextPage()}
          disabled={query.isFetchingNextPage}
        >
          {query.isFetchingNextPage ? "Đang tải…" : "Tải thêm"}
        </Button>
      )}
    </div>
  );
}
