"use client";

import { usePathname, useRouter } from "next/navigation";
import { Suspense, useEffect } from "react";

import { AppSidebar } from "@/components/app-sidebar";
import { AdminRealtimeProvider } from "@/components/realtime-provider";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import { SidebarInset, SidebarProvider, SidebarTrigger } from "@/components/ui/sidebar";
import { Skeleton } from "@/components/ui/skeleton";
import { useCurrentAdmin } from "@/hooks/use-current-admin";
import { activeNavItem } from "@/lib/admin-navigation";
import { ADMIN_CHANGE_PASSWORD, ADMIN_LOGIN } from "@/lib/admin-paths";
import { adminTokens } from "@/lib/api-client";
import { UnauthenticatedError } from "@/lib/current-admin";

// Khung chung của mọi trang quản trị: chỉ hiển thị khi đã lấy được tài khoản đang đăng nhập.
export function DashboardShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const { data: admin, error, refetch, isFetching } = useCurrentAdmin();
  const page = activeNavItem(pathname);
  const unauthenticated = error instanceof UnauthenticatedError;
  const mustChangePassword = admin?.must_change_password === true;

  useEffect(() => {
    // Giữ cả query string để đăng nhập xong quay lại đúng trang và bộ lọc.
    if (unauthenticated) router.replace(`${ADMIN_LOGIN}?next=${encodeURIComponent(pathname + window.location.search)}`);
  }, [unauthenticated, pathname, router]);

  useEffect(
    () =>
      // Phiên kết thúc ngay ở tab này (gateway đóng 4003 rồi refresh hết phiên, hoặc 401 không refresh được): về trang đăng
      // nhập luôn, không đợi tới lời gọi /me kế tiếp. Đăng xuất / khóa tài khoản tự chuyển trang sau đó nên lần replace này vô hại.
      adminTokens.subscribe((event) => {
        if (event !== "signed-out") return;
        router.replace(`${ADMIN_LOGIN}?next=${encodeURIComponent(window.location.pathname + window.location.search)}`);
      }),
    [router],
  );

  useEffect(() => {
    // API chặn mọi chức năng khác (403 password_change_required) tới khi đổi mật khẩu.
    if (mustChangePassword) router.replace(ADMIN_CHANGE_PASSWORD);
  }, [mustChangePassword, router]);

  // Lỗi mạng / 5xx không phải hết phiên: cho thử lại thay vì đẩy về trang đăng nhập.
  if (error && !unauthenticated) {
    return (
      <main className="flex min-h-svh flex-col items-center justify-center gap-3 p-4 text-center">
        <p className="text-muted-foreground">{error.message}</p>
        <Button variant="outline" onClick={() => refetch()} disabled={isFetching}>
          {isFetching ? "Đang thử lại…" : "Thử lại"}
        </Button>
      </main>
    );
  }

  if (!admin || mustChangePassword) return <ShellSkeleton />;

  // Ẩn menu chưa đủ: chặn luôn khi mở thẳng URL của module ngoài quyền. API vẫn là nơi kiểm quyền thật.
  const allowed = !page || page.roles.includes(admin.role);

  return (
    <AdminRealtimeProvider>
      <SidebarProvider>
        <AppSidebar admin={admin} />
        {/* min-w-0: phần nội dung là phần tử flex, thiếu nó thì bảng rộng (editor trường, danh sách nhiều cột) đẩy cả trang
          tràn ngang thay vì cuộn trong khung overflow-x-auto của bảng. */}
        <SidebarInset className="min-w-0">
          <header className="bg-card flex h-14 shrink-0 items-center gap-2 border-b px-4">
            <SidebarTrigger className="-ml-1" />
            <Separator orientation="vertical" className="mr-2 data-vertical:h-4 data-vertical:self-center" />
            <h1 className="text-base font-semibold">{page?.title ?? "Quản trị"}</h1>
          </header>
          <div className="flex flex-1 flex-col gap-4 p-4">
            {allowed ? (
              <Suspense fallback={<Skeleton className="h-40 w-full" />}>{children}</Suspense>
            ) : (
              <p className="text-muted-foreground">Bạn không có quyền truy cập chức năng này.</p>
            )}
          </div>
        </SidebarInset>
      </SidebarProvider>
    </AdminRealtimeProvider>
  );
}

export function ShellSkeleton() {
  return (
    <div className="flex min-h-svh" aria-busy="true" aria-label="Đang tải">
      <Skeleton className="hidden w-64 rounded-none md:block" />
      <div className="flex flex-1 flex-col gap-4 p-4">
        <Skeleton className="h-8 w-48" />
        <Skeleton className="h-40 w-full" />
      </div>
    </div>
  );
}
