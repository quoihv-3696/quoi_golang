import Link from "next/link";

import type { DataTableColumn } from "@/components/data-table/data-table";
import { StatusBadge } from "@/components/status-badge";
import { Badge } from "@/components/ui/badge";
import { formatDateTimeMinute } from "@/lib/activity-logs";
import type { AdminApplicationRow, ApplicationTab } from "@/lib/admin-applications";
import { ADMIN_HOME } from "@/lib/admin-paths";
import { cn } from "@/lib/utils";

export const adminApplicationPath = (id: number) => `${ADMIN_HOME}/applications/${id}`;

type Row = AdminApplicationRow;
type LastAction = NonNullable<Row["my_last_action"]>;

const ACTION_TEXT: Record<NonNullable<LastAction["action"]>, string> = {
  forward: "Đã chuyển",
  request_supplement: "Đã yêu cầu bổ sung",
  approve: "Đã duyệt",
  reject: "Đã từ chối",
  return_result: "Đã trả kết quả",
  upload_response: "Đã gửi văn bản trả lời",
};

// Thao tác cuối của tôi, vd. "Đã chuyển cho Trần Văn B lúc 10:30" / "Đã duyệt lúc …".
function lastActionText(action: LastAction): string {
  const base = (action.action && ACTION_TEXT[action.action]) ?? action.action ?? "";
  const to = action.recipient?.full_name ? ` cho ${action.recipient.full_name}` : "";
  return `${base}${to} lúc ${formatDateTimeMinute(action.at)}`;
}

// Hồ sơ mới (chưa xem) in đậm để dễ thấy.
function Text({ row, children }: { row: Row; children: React.ReactNode }) {
  return <span className={cn(row.is_new && "font-semibold")}>{children}</span>;
}

const dash = <span className="text-muted-foreground">—</span>;

// Cột thay đổi theo tab: đang xử lý (nhận lúc nào), đã xử lý (tôi làm gì, ai đang giữ), tất cả (nộp lúc nào, ai đang giữ).
export function applicationColumns(tab: ApplicationTab): DataTableColumn<Row>[] {
  const base: DataTableColumn<Row>[] = [
    {
      id: "code",
      header: "Mã hồ sơ",
      className: "whitespace-nowrap",
      cell: (row) => (
        <span className="flex items-center gap-2">
          <Link
            href={adminApplicationPath(row.id ?? 0)}
            className={cn("font-mono underline-offset-4 hover:underline", row.is_new && "font-semibold")}
          >
            {row.code}
          </Link>
          {row.is_new && <Badge>Mới</Badge>}
        </span>
      ),
    },
    {
      id: "service",
      header: "Dịch vụ",
      className: "min-w-40 whitespace-normal",
      cell: (r) => <Text row={r}>{r.service?.name}</Text>,
    },
    {
      id: "citizen",
      header: "Người nộp",
      className: "min-w-32",
      cell: (r) => <Text row={r}>{r.citizen?.full_name}</Text>,
    },
    { id: "department", header: "Phòng ban", className: "min-w-32 whitespace-normal", cell: (r) => r.department },
    {
      id: "status",
      header: "Trạng thái",
      cell: (r) => <StatusBadge status={r.status ?? ""} returned={!!r.returned_at} />,
    },
  ];
  const holder: DataTableColumn<Row> = {
    id: "assignee",
    header: "Đang giữ",
    className: "min-w-28",
    cell: (r) => r.assignee?.full_name ?? dash,
  };
  const submitted: DataTableColumn<Row> = {
    id: "submitted",
    header: "Nộp lúc",
    className: "whitespace-nowrap",
    cell: (r) => formatDateTimeMinute(r.submitted_at),
  };
  if (tab === "holding") {
    return [
      ...base,
      submitted,
      {
        id: "received",
        header: "Nhận lúc",
        className: "whitespace-nowrap",
        cell: (r) => (r.received_at ? formatDateTimeMinute(r.received_at) : dash),
      },
    ];
  }
  if (tab === "handled") {
    return [
      ...base,
      {
        id: "my-action",
        header: "Thao tác của tôi",
        className: "min-w-48 whitespace-normal",
        cell: (r) => (r.my_last_action ? lastActionText(r.my_last_action) : dash),
      },
      holder,
    ];
  }
  return [...base, submitted, holder];
}
