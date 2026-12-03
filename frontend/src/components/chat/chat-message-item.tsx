import { formatDateTimeMinute } from "@/lib/activity-logs";
import type { ChatMessageRow } from "@/lib/chat-message-grouping";
import { cn } from "@/lib/utils";

// Bo góc theo vị trí trong cụm (kiểu Messenger): các tin trong cùng cụm dính nhau ở phía người gửi, tin lẻ bo tròn đều.
function bubbleCorners(mine: boolean, startsGroup: boolean, endsGroup: boolean): string {
  if (startsGroup && endsGroup) return "";
  if (startsGroup) return mine ? "rounded-br-md" : "rounded-bl-md";
  if (endsGroup) return mine ? "rounded-tr-md" : "rounded-tl-md";
  return mine ? "rounded-r-md" : "rounded-l-md";
}

// Một tin nhắn. Nội dung là text thuần: React escape sẵn, xuống dòng giữ bằng white-space: pre-wrap (không chèn HTML
// thô). Không in giờ gửi (ngày nằm trên gạch ngang ngày); giờ đầy đủ xem bằng cách rê chuột lên tin.
export function ChatMessageItem({ row, mine }: { row: ChatMessageRow; mine: boolean }) {
  const { message, startsGroup, endsGroup } = row;
  return (
    <li
      data-message-id={message.id}
      className={cn("flex flex-col gap-0.5", mine ? "items-end" : "items-start", startsGroup ? "mt-3" : "mt-0.5")}
    >
      {startsGroup && !mine && <span className="text-muted-foreground px-3 text-xs">{message.sender_name}</span>}
      <p
        title={formatDateTimeMinute(message.created_at)}
        className={cn(
          "max-w-[85%] rounded-2xl px-3 py-2 text-sm break-words whitespace-pre-wrap",
          mine ? "bg-primary text-primary-foreground" : "bg-muted",
          bubbleCorners(mine, startsGroup, endsGroup),
        )}
      >
        {message.body}
      </p>
    </li>
  );
}

// Gạch ngang ghi ngày, đặt trước tin đầu tiên của mỗi ngày.
export function ChatDayDivider({ label }: { label: string }) {
  return (
    <li role="separator" aria-label={label} className="text-muted-foreground mt-4 mb-1 flex items-center gap-3 text-xs">
      <span className="bg-border h-px flex-1" />
      <span>{label}</span>
      <span className="bg-border h-px flex-1" />
    </li>
  );
}
