"use client";

import Link from "next/link";

import { APPLICATION_STATUS_TONE } from "@/components/status-badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useApplicationStatusCounts } from "@/hooks/use-application-status-counts";
import { ADMIN_APPLICATIONS } from "@/lib/admin-paths";
import type { StaffRole } from "@/lib/admin-roles";
import { APPLICATION_STATUS_LABELS, type ApplicationStatus } from "@/lib/application-status";
import { cn } from "@/lib/utils";

const numberFormat = new Intl.NumberFormat("vi-VN");

// Tab "đang giữ" của staff gồm cả hồ sơ đã quyết định nhưng chưa trả kết quả → ghi chú để không đọc nhầm
// "Đã duyệt: 0" thành "chưa duyệt hồ sơ nào".
const PENDING_RETURN: ReadonlySet<ApplicationStatus> = new Set<ApplicationStatus>(["approved", "rejected"]);
const PENDING_RETURN_NOTE = "chưa trả kết quả";

// Nhãn đọc cho trình đọc màn hình: đang tải / không có số liệu / số đã định dạng. Lỗi tải lại nền mà vẫn còn số cũ
// thì đọc số cũ (dòng cảnh báo bên dưới báo lỗi riêng).
function cardAriaLabel(label: string, total: number | undefined, isLoading: boolean) {
  if (isLoading) return `${label}: đang tải`;
  if (total === undefined) return `${label}: không tải được số liệu`;
  return `${label}: ${numberFormat.format(total)} hồ sơ`;
}

// Thẻ số liệu hồ sơ theo trạng thái; bấm mở danh sách đã lọc đúng tab + trạng thái.
export function ApplicationStatusStatCards({ role }: { role: StaffRole }) {
  const { tab, items, hasError, isRetrying, retryFailed } = useApplicationStatusCounts(role);
  const heading = role === "staff" ? "Hồ sơ bạn đang giữ" : "Hồ sơ trong phạm vi";

  return (
    <section aria-labelledby="status-stats-heading" className="flex flex-col gap-3">
      <h2 id="status-stats-heading" className="text-lg font-semibold">
        {heading}
      </h2>
      <ul className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-5">
        {items.map(({ status, total, isLoading }) => {
          const note = role === "staff" && PENDING_RETURN.has(status) ? PENDING_RETURN_NOTE : undefined;
          const label = note ? `${APPLICATION_STATUS_LABELS[status]}, ${note}` : APPLICATION_STATUS_LABELS[status];
          return (
            <li key={status}>
              <Link
                href={`${ADMIN_APPLICATIONS}?tab=${tab}&status=${status}`}
                aria-label={cardAriaLabel(label, total, isLoading)}
                className="focus-visible:ring-ring bg-card hover:bg-muted/50 block rounded-xl border p-4 transition-colors outline-none focus-visible:ring-2"
              >
                <span
                  className={cn(
                    "inline-flex items-center rounded-full border px-2 py-0.5 text-xs font-medium",
                    APPLICATION_STATUS_TONE[status],
                  )}
                >
                  {APPLICATION_STATUS_LABELS[status]}
                </span>
                {isLoading ? (
                  <Skeleton className="mt-3 h-8 w-16" />
                ) : (
                  <p className="mt-3 text-3xl font-semibold tabular-nums">
                    {total === undefined ? "—" : numberFormat.format(total)}
                  </p>
                )}
                {note && <p className="text-muted-foreground mt-1 text-xs">{note}</p>}
              </Link>
            </li>
          );
        })}
      </ul>
      {hasError && (
        <p role="alert" className="text-destructive flex flex-wrap items-center gap-2 text-sm">
          Không tải được một số số liệu.
          <Button variant="outline" size="sm" onClick={retryFailed} disabled={isRetrying}>
            {isRetrying ? "Đang thử lại…" : "Thử lại"}
          </Button>
        </p>
      )}
    </section>
  );
}
