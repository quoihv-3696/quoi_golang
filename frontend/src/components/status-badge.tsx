import { Badge } from "@/components/ui/badge";
import { APPLICATION_STATUS_LABELS, type ApplicationStatus } from "@/lib/application-status";
import { cn } from "@/lib/utils";

// Màu huy hiệu theo trạng thái (token --status-* trong globals.css); nguồn duy nhất cho badge, thông báo, thẻ số liệu.
export const APPLICATION_STATUS_TONE: Record<ApplicationStatus, string> = {
  received: "bg-status-received text-status-received-foreground border-status-received-border",
  processing: "bg-status-processing text-status-processing-foreground border-status-processing-border",
  supplement_required: "bg-status-supplement text-status-supplement-foreground border-status-supplement-border",
  approved: "bg-status-approved text-status-approved-foreground border-status-approved-border",
  rejected: "bg-status-rejected text-status-rejected-foreground border-status-rejected-border",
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
      <Badge variant="secondary" className={APPLICATION_STATUS_TONE[known]}>
        {APPLICATION_STATUS_LABELS[known] ?? status}
      </Badge>
      {returned && <Badge variant="outline">Đã trả kết quả</Badge>}
    </span>
  );
}
