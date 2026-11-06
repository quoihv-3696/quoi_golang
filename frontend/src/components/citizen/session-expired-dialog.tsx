"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { CitizenCredentialsForm } from "@/components/citizen/citizen-credentials-form";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { useSessionExpired } from "@/hooks/use-session-expired";
import { CITIZEN_LOGIN } from "@/lib/citizen-paths";

// Hộp thoại đăng nhập lại tại chỗ, đặt một lần ở layout công dân. Mở khi trang cần đăng nhập báo phiên hết hạn giữa chừng
// (useRequireCitizen); trang và form phía sau giữ nguyên nên chữ và tệp đã nhập không mất, đăng nhập xong hộp thoại tự
// đóng và người dùng bấm nộp lại. Không đóng được bằng Esc / bấm ra ngoài: đóng mà chưa có phiên thì mọi lần nộp đều 401.
// Muốn dùng tài khoản khác thì sang /login (chấp nhận mất form).
export function SessionExpiredDialog() {
  const citizenIdNumber = useSessionExpired();
  const pathname = usePathname();
  return (
    <Dialog open={citizenIdNumber !== null} onOpenChange={() => undefined}>
      <DialogContent showCloseButton={false}>
        <DialogHeader>
          <DialogTitle>Phiên đăng nhập đã hết hạn</DialogTitle>
          <DialogDescription>
            Nhập lại mật khẩu để tiếp tục ngay tại trang này. Trang nộp hồ sơ giữ nguyên chữ và tệp bạn đã nhập; đăng
            nhập xong bạn bấm gửi lại.
          </DialogDescription>
        </DialogHeader>
        <CitizenCredentialsForm lockedCitizenId={citizenIdNumber || undefined}>
          <p className="text-muted-foreground text-center text-sm">
            <Link
              href={`${CITIZEN_LOGIN}?next=${encodeURIComponent(pathname)}`}
              className="text-foreground underline underline-offset-4"
            >
              Đăng nhập tài khoản khác
            </Link>{" "}
            (nội dung đang nhập sẽ mất)
          </p>
        </CitizenCredentialsForm>
      </DialogContent>
    </Dialog>
  );
}
