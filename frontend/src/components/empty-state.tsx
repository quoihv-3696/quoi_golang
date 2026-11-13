import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

import { cn } from "@/lib/utils";

type EmptyStateProps = {
  icon: LucideIcon;
  title: string;
  description?: ReactNode;
  action?: ReactNode;
  // Bản gọn dùng trong bảng.
  compact?: boolean;
  className?: string;
};

// Trạng thái rỗng: biểu tượng + tiêu đề + mô tả + hành động tùy chọn.
export function EmptyState({ icon: Icon, title, description, action, compact = false, className }: EmptyStateProps) {
  return (
    <div
      className={cn(
        "flex flex-col items-center gap-2 text-center",
        compact ? "p-4" : "rounded-xl border border-dashed p-8",
        className,
      )}
    >
      <span className="bg-primary-soft text-primary-soft-foreground flex size-10 items-center justify-center rounded-full">
        <Icon className="size-5" aria-hidden />
      </span>
      <p className="font-medium">{title}</p>
      {description && <p className="text-muted-foreground text-sm">{description}</p>}
      {action}
    </div>
  );
}
