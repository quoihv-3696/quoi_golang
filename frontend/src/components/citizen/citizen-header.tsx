"use client";

import { Landmark, LogOut, UserRound } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { toast } from "sonner";

import { NotificationBell } from "@/components/citizen/notification-bell";
import { Button, buttonVariants } from "@/components/ui/button";
import { useCurrentCitizen } from "@/hooks/use-current-citizen";
import { logoutCitizen } from "@/lib/citizen-auth";
import {
  CITIZEN_APPLICATIONS,
  CITIZEN_AUTH_PAGES,
  CITIZEN_LOGIN,
  CITIZEN_PASSWORD,
  CITIZEN_PROFILE,
  CITIZEN_REGISTER,
} from "@/lib/citizen-paths";

// Header trang công dân: khách thấy Đăng nhập / Đăng ký (kèm ?next= để quay lại trang đang xem), công dân đã đăng nhập
// thấy tên và Đăng xuất (phiên nằm ở cookie, xác nhận qua /api/me).
export function CitizenHeader() {
  const pathname = usePathname();
  const { signedIn, citizen, isLoading, error, refetch } = useCurrentCitizen();
  const next = CITIZEN_AUTH_PAGES.includes(pathname) || pathname === "/" ? "" : `?next=${encodeURIComponent(pathname)}`;

  async function logout() {
    if (await logoutCitizen()) toast.success("Đã đăng xuất.");
    // Máy chủ chưa thu hồi được phiên (mạng / 503): cookie còn hiệu lực nên giao diện vẫn giữ trạng thái đăng nhập.
    else toast.error("Chưa đăng xuất được do không kết nối được máy chủ, vui lòng thử lại.");
  }

  return (
    <header className="bg-background/95 sticky top-0 z-20 border-b backdrop-blur">
      <div className="mx-auto flex h-14 w-full max-w-6xl items-center gap-3 px-4 sm:gap-6">
        {/* Màn hẹp chỉ hiện biểu tượng để tên công dân và nút đăng xuất đủ chỗ trên một dòng. */}
        <Link href="/" aria-label="Dịch vụ công trực tuyến" className="flex shrink-0 items-center gap-2 font-semibold">
          <Landmark className="text-primary size-5" />
          <span className="hidden sm:inline">Dịch vụ công trực tuyến</span>
        </Link>
        <nav className="text-muted-foreground hidden text-sm sm:block">
          <Link href="/" className="hover:text-foreground">
            Danh mục dịch vụ
          </Link>
          {signedIn && !citizen?.must_change_password && (
            <Link href={CITIZEN_APPLICATIONS} className="hover:text-foreground ml-4">
              Hồ sơ của tôi
            </Link>
          )}
        </nav>
        <div className="ml-auto flex min-w-0 items-center gap-2">
          {isLoading ? (
            // Chờ GET /api/me xác nhận cookie phiên, tránh nháy nút Đăng nhập với người đã đăng nhập.
            <span className="bg-muted h-8 w-32 animate-pulse rounded-md" aria-hidden />
          ) : signedIn ? (
            <>
              {error ? (
                // 5xx / mất mạng khi đọc /api/me (401 thì header về trạng thái khách).
                <span className="text-destructive flex items-center gap-1 text-sm">
                  Không tải được tài khoản.
                  <Button variant="link" size="sm" className="px-1" onClick={() => refetch()}>
                    Thử lại
                  </Button>
                </span>
              ) : (
                <Link href={CITIZEN_PROFILE} className="hover:text-primary flex min-w-0 items-center gap-1.5 text-sm">
                  <UserRound className="text-muted-foreground size-4 shrink-0" />
                  <span className="max-w-24 truncate sm:max-w-60" title={citizen?.full_name}>
                    {citizen?.full_name}
                  </span>
                </Link>
              )}
              {/* Tài khoản phải đổi mật khẩu bị API thông báo từ chối (403), nên chưa hiện chuông. */}
              {citizen && !error && !citizen.must_change_password && <NotificationBell citizenId={citizen.id} />}
              <Button variant="ghost" size="sm" onClick={logout}>
                <LogOut />
                Đăng xuất
              </Button>
            </>
          ) : (
            <>
              <Link href={`${CITIZEN_LOGIN}${next}`} className={buttonVariants({ variant: "ghost", size: "sm" })}>
                Đăng nhập
              </Link>
              <Link href={`${CITIZEN_REGISTER}${next}`} className={buttonVariants({ size: "sm" })}>
                Đăng ký
              </Link>
            </>
          )}
        </div>
      </div>
      {citizen?.must_change_password && (
        <p className="border-t bg-amber-50 px-4 py-2 text-center text-sm text-amber-900 dark:bg-amber-950 dark:text-amber-100">
          Tài khoản của bạn cần đổi mật khẩu trước khi sử dụng các dịch vụ trực tuyến.
          {pathname !== CITIZEN_PASSWORD && (
            <Link href={CITIZEN_PASSWORD} className="ml-2 font-medium underline underline-offset-4">
              Đổi mật khẩu ngay
            </Link>
          )}
        </p>
      )}
    </header>
  );
}
