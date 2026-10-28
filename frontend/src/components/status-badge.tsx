import { Badge } from "@/components/ui/badge";
import { cn } from "@/lib/utils";

// Mã và tên trạng thái hồ sơ, khớp dữ liệu seed bảng application_statuses (SeedStatuses).
export type ApplicationStatus = "received" | "processing" | "supplement_required" | "approved" | "rejected";

const STATUS_STYLES: Record<ApplicationStatus, { label: string; className: string }> = {
  received: { label: "Đã tiếp nhận", className: "bg-sky-100 text-sky-800 dark:bg-sky-950 dark:text-sky-200" },
  processing: { label: "Đang xử lý", className: "bg-amber-100 text-amber-800 dark:bg-amber-950 dark:text-amber-200" },
  supplement_required: {
    label: "Yêu cầu bổ sung",
    className: "bg-orange-100 text-orange-800 dark:bg-orange-950 dark:text-orange-200",
  },
  approved: {
    label: "Đã duyệt",
    className: "bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200",
  },
  rejected: { label: "Bị từ chối", className: "bg-red-100 text-red-800 dark:bg-red-950 dark:text-red-200" },
};

type StatusBadgeProps = {
  status: string;
  // Hồ sơ đã trả kết quả (returned_at khác null) hiển thị thêm nhãn riêng.
  returned?: boolean;
  className?: string;
};

export function StatusBadge({ status, returned, className }: StatusBadgeProps) {
  const style = STATUS_STYLES[status as ApplicationStatus];
  return (
    <span className={cn("inline-flex items-center gap-1", className)}>
      <Badge variant="secondary" className={style?.className}>
        {style?.label ?? status}
      </Badge>
      {returned && <Badge variant="outline">Đã trả kết quả</Badge>}
    </span>
  );
}
