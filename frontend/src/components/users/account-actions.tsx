"use client";

import { Lock, LockOpen, Trash2 } from "lucide-react";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { ResetPasswordDialog } from "@/components/users/reset-password-dialog";
import { Button } from "@/components/ui/button";

type AccountActionsProps = {
  name: string;
  locked: boolean;
  // false = ẩn khóa / xóa (chính tài khoản đang đăng nhập); API vẫn chặn bằng 422.
  canLockOrDelete: boolean;
  onToggleLock: () => Promise<void>;
  onResetPassword: (password: string) => Promise<void>;
  onDelete: () => Promise<void>;
  deleteDescription: string;
};

// Khóa / mở khóa, cấp lại mật khẩu và xóa của trang chi tiết người dùng; mỗi thao tác đều hỏi xác nhận. Lỗi 409 / 422 của
// API được ConfirmDialog báo bằng toast nên hiện nguyên thông báo tiếng Việt.
export function AccountActions({
  name,
  locked,
  canLockOrDelete,
  onToggleLock,
  onResetPassword,
  onDelete,
  deleteDescription,
}: AccountActionsProps) {
  return (
    <div className="flex flex-wrap gap-2">
      {canLockOrDelete && (
        <ConfirmDialog
          title={locked ? `Mở khóa ${name}?` : `Khóa ${name}?`}
          description={
            locked
              ? "Người dùng đăng nhập lại được bình thường."
              : "Người dùng bị đăng xuất khỏi mọi phiên và không đăng nhập được cho tới khi được mở khóa."
          }
          confirmLabel={locked ? "Mở khóa" : "Khóa tài khoản"}
          destructive={!locked}
          onConfirm={onToggleLock}
          trigger={
            <Button variant="outline">
              {locked ? <LockOpen /> : <Lock />}
              {locked ? "Mở khóa" : "Khóa"}
            </Button>
          }
        />
      )}
      <ResetPasswordDialog name={name} onReset={onResetPassword} />
      {canLockOrDelete && (
        <ConfirmDialog
          title={`Xóa ${name}?`}
          description={deleteDescription}
          confirmLabel="Xóa tài khoản"
          destructive
          onConfirm={onDelete}
          trigger={
            <Button variant="destructive">
              <Trash2 />
              Xóa
            </Button>
          }
        />
      )}
    </div>
  );
}
