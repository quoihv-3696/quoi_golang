import { Badge } from "@/components/ui/badge";
import { APPLICATION_STATUS_LABELS, type ApplicationStatus } from "@/lib/application-status";
import { cn } from "@/lib/utils";

// Màu huy hiệu theo trạng thái; nhãn lấy từ APPLICATION_STATUS_LABELS.
const STATUS_CLASSES: Record<ApplicationStatus, string> = {
  received: "bg-sky-100 text-sky-800 dark:bg-sky-950 dark:text-sky-200",
  processing: "bg-amber-100 text-amber-800 dark:bg-amber-950 dark:text-amber-200",
  supplement_required: "bg-orange-100 text-orange-800 dark:bg-orange-950 dark:text-orange-200",
  approved: "bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200",
  rejected: "bg-red-100 text-red-800 dark:bg-red-950 dark:text-red-200",
};

type StatusBadgeProps = {
  status: string;
  // Hồ sơ đã trả kết quả (returned_at khác null) hiển thị thêm nhãn riêng.
  returned?: boolean;
  className?: string;
};

export function StatusBadge({ status, returned, className }: StatusBadgeProps) {
  const known = status as ApplicationStatus;
  return (
    <span className={cn("inline-flex items-center gap-1", className)}>
      <Badge variant="secondary" className={STATUS_CLASSES[known]}>
        {APPLICATION_STATUS_LABELS[known] ?? status}
      </Badge>
      {returned && <Badge variant="outline">Đã trả kết quả</Badge>}
    </span>
  );
}
