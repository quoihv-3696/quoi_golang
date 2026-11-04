"use client";

import { Ban, CheckCircle2, FilePlus2, FileWarning, type LucideIcon } from "lucide-react";

import Link from "next/link";

import { Badge } from "@/components/ui/badge";
import { formatDateTimeMinute } from "@/lib/activity-logs";
import type { CitizenNotification, NotificationType } from "@/lib/citizen-notifications";
import { applicationPath } from "@/lib/citizen-paths";
import { cn } from "@/lib/utils";

const TYPE_STYLES: Record<NotificationType, { label: string; icon: LucideIcon; className: string }> = {
  received: {
    label: "Đã tiếp nhận",
    icon: FilePlus2,
    className: "bg-sky-100 text-sky-800 dark:bg-sky-950 dark:text-sky-200",
  },
  supplement_required: {
    label: "Yêu cầu bổ sung",
    icon: FileWarning,
    className: "bg-orange-100 text-orange-800 dark:bg-orange-950 dark:text-orange-200",
  },
  approved: {
    label: "Đã duyệt",
    icon: CheckCircle2,
    className: "bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200",
  },
  rejected: { label: "Bị từ chối", icon: Ban, className: "bg-red-100 text-red-800 dark:bg-red-950 dark:text-red-200" },
};

type Props = { item: CitizenNotification; onRead: (id: number) => void };

// Một thông báo: chưa đọc có chấm xanh, nền nhạt và tiêu đề đậm, là nút bấm để đánh dấu đã đọc (trình đọc màn hình
// vẫn đọc đủ nội dung, kèm chữ ẩn "chưa đọc"). Đã đọc vẫn là chính nút đó nhưng aria-disabled và ra khỏi thứ tự Tab:
// đổi sang thẻ khác thì React gỡ nút đang focus và người dùng bàn phím bị đẩy về đầu trang; giữ nút thì focus ở yên
// chỗ vừa bấm, Tab tiếp theo sang thông báo chưa đọc kế. Mã hồ sơ là liên kết tới chi tiết hồ sơ, nằm ngoài nút (không
// lồng thẻ a trong button) và cũng đánh dấu đã đọc khi bấm.
export function NotificationItem({ item, onRead }: Props) {
  const unread = !item.read_at;
  const id = item.id;

  const markRead = () => unread && id !== undefined && onRead(id);

  return (
    <li className={cn("transition-colors", unread && "bg-primary/5 hover:bg-primary/10")}>
      <button
        type="button"
        aria-disabled={unread ? undefined : true}
        tabIndex={unread ? undefined : -1}
        onClick={markRead}
        className={cn(
          "flex w-full items-start gap-3 p-4 text-left",
          item.application_code ? "pb-1" : "",
          !unread && "cursor-default",
        )}
      >
        <NotificationContent item={item} unread={unread} />
        {unread && <span className="sr-only">(chưa đọc, bấm để đánh dấu đã đọc)</span>}
      </button>
      {item.application_code && (
        <p className="text-muted-foreground px-4 pt-0 pb-4 pl-9 text-xs">
          Mã hồ sơ:{" "}
          <Link
            href={applicationPath(item.application_code)}
            onClick={markRead}
            className="text-primary font-medium underline-offset-4 hover:underline"
          >
            {item.application_code}
          </Link>
        </p>
      )}
    </li>
  );
}

function NotificationContent({ item, unread }: { item: CitizenNotification; unread: boolean }) {
  const style = item.type ? TYPE_STYLES[item.type] : undefined;
  const Icon = style?.icon;
  return (
    <>
      <span aria-hidden className={cn("mt-2 size-2 shrink-0 rounded-full", unread ? "bg-primary" : "bg-transparent")} />
      <span className="flex min-w-0 flex-1 flex-col gap-1.5">
        <span className="flex flex-wrap items-center gap-2">
          {style && Icon && (
            <Badge variant="secondary" className={style.className}>
              <Icon />
              {style.label}
            </Badge>
          )}
          <time className="text-muted-foreground text-xs" dateTime={item.created_at}>
            {formatDateTimeMinute(item.created_at)}
          </time>
        </span>
        <span className={cn("text-sm break-words", unread ? "font-semibold" : "font-medium")}>{item.title}</span>
        <span className="text-muted-foreground text-sm break-words">{item.body}</span>
      </span>
    </>
  );
}
