"use client";

import { MessageSquareText, ShieldAlert } from "lucide-react";

import { ChatComposer } from "@/components/chat/chat-composer";
import { ChatMessageList } from "@/components/chat/chat-message-list";
import { EmptyState } from "@/components/empty-state";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useChatMessages, useMarkThreadRead } from "@/hooks/use-chat-messages";
import { useCurrentAdmin } from "@/hooks/use-current-admin";
import { isNoAccess, NO_ACCESS_MESSAGE } from "@/lib/admin-chat";

// Khung trò chuyện của một thread (tin + ô soạn), dùng chung cho trang Tin nhắn và panel trong chi tiết hồ sơ.
// Không có quyền (404) thì chỉ hiện thông báo, không có ô soạn và không tự chuyển trang.
export function ChatConversation({ threadId }: { threadId: number }) {
  const { data: admin } = useCurrentAdmin();
  const { query, messages } = useChatMessages(threadId);
  // Đánh dấu đọc tới tin mới nhất của NGƯỜI KHÁC (server chỉ đếm tin của người khác là chưa đọc). Không dùng tin mới nhất
  // nói chung: tin vừa gửi của mình có thể vượt lên trước tin của người khác vừa tới, bỏ qua thì tin đó không bao giờ được
  // đánh dấu; dùng thì thừa một PUT mỗi lần tự gửi.
  const newestFromOthers = admin ? messages.findLast((m) => m.sender_id !== admin.id) : undefined;
  useMarkThreadRead(threadId, newestFromOthers?.id);

  if (query.error && isNoAccess(query.error)) {
    return (
      <div className="flex flex-1 items-center justify-center p-4">
        <EmptyState icon={ShieldAlert} title={NO_ACCESS_MESSAGE} compact />
      </div>
    );
  }
  if (query.isPending || !admin) {
    return <Skeleton className="m-3 flex-1" aria-label="Đang tải tin nhắn" />;
  }
  if (query.error && !query.data) {
    return (
      <div className="flex flex-1 flex-col items-center justify-center gap-2 p-4">
        <p className="text-destructive text-sm">{query.error.message}</p>
        <Button variant="outline" onClick={() => void query.refetch()}>
          Thử lại
        </Button>
      </div>
    );
  }

  return (
    <>
      {messages.length === 0 ? (
        <div className="flex flex-1 items-center justify-center p-4">
          <EmptyState icon={MessageSquareText} title="Chưa có tin nhắn" description="Hãy gửi tin đầu tiên." compact />
        </div>
      ) : (
        <ChatMessageList
          threadId={threadId}
          messages={messages}
          currentUserId={admin.id}
          hasOlder={query.hasNextPage}
          loadingOlder={query.isFetchingNextPage}
          olderError={query.isFetchNextPageError ? query.error?.message : undefined}
          onLoadOlder={() => void query.fetchNextPage()}
        />
      )}
      <ChatComposer threadId={threadId} />
    </>
  );
}
