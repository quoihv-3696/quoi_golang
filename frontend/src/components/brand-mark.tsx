import { cn } from "@/lib/utils";

const BRAND_NAME = "Dịch vụ công trực tuyến";

type BrandMarkProps = {
  size?: "sm" | "md";
  // Hiện thêm tên cổng bên cạnh logo.
  withText?: boolean;
  className?: string;
};

// Logo tự vẽ: chữ "DV" trong ô đỏ bo góc (không dùng quốc huy / nhận diện cơ quan nhà nước).
export function BrandMark({ size = "md", withText = false, className }: BrandMarkProps) {
  return (
    <span className={cn("flex items-center gap-2 font-semibold", className)}>
      <span
        aria-hidden={withText}
        aria-label={withText ? undefined : BRAND_NAME}
        role={withText ? undefined : "img"}
        className={cn(
          "bg-primary text-primary-foreground flex shrink-0 items-center justify-center rounded-lg font-bold tracking-tight",
          size === "sm" ? "size-8 text-sm" : "size-10 text-base",
        )}
      >
        DV
      </span>
      {withText && <span>{BRAND_NAME}</span>}
    </span>
  );
}
