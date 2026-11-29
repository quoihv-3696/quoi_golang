import type { ChatMessage } from "@/lib/admin-chat";
import { formatDateTimeMinute } from "@/lib/activity-logs";
import { cn } from "@/lib/utils";

// Một tin nhắn. Nội dung là text thuần: React escape sẵn, xuống dòng giữ bằng white-space: pre-wrap (không chèn HTML
// thô).
export function ChatMessageItem({ message, mine }: { message: ChatMessage; mine: boolean }) {
  return (
    <li data-message-id={message.id} className={cn("flex flex-col gap-0.5", mine ? "items-end" : "items-start")}>
      <div className="text-muted-foreground flex items-baseline gap-2 text-xs">
        {!mine && <span className="text-foreground font-medium">{message.sender_name}</span>}
        <time dateTime={message.created_at}>{formatDateTimeMinute(message.created_at)}</time>
      </div>
      <p
        className={cn(
          "max-w-[85%] rounded-2xl px-3 py-2 text-sm break-words whitespace-pre-wrap",
          mine ? "bg-primary text-primary-foreground rounded-br-sm" : "bg-muted rounded-bl-sm",
        )}
      >
        {message.body}
      </p>
    </li>
  );
}
