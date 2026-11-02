"use client";

import { useSearchParams } from "next/navigation";

// Thông báo ở trang đăng nhập sau khi AccountLockedWatcher tự đăng xuất vì tài khoản bị khóa (?reason=locked).
// Cần nằm trong <Suspense> vì useSearchParams.
export function LockedNotice() {
  if (useSearchParams().get("reason") !== "locked") return null;
  return (
    <p
      role="alert"
      className="border-destructive/40 bg-destructive/10 text-destructive mb-4 rounded-lg border p-3 text-sm"
    >
      <strong className="font-medium">Tài khoản đã bị khóa.</strong> Vui lòng liên hệ quản trị viên để được mở khóa.
    </p>
  );
}
