"use client";

import { Button } from "@/components/ui/button";

// Lỗi tải dữ liệu (mạng / 5xx) kèm nút thử lại trên các trang công dân cần đăng nhập.
export function LoadError({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <p className="text-destructive text-sm">
      {message}{" "}
      <Button variant="link" size="sm" className="px-1" onClick={onRetry}>
        Thử lại
      </Button>
    </p>
  );
}
