import Link from "next/link";
import { Suspense } from "react";

import { CitizenHeader } from "@/components/citizen/citizen-header";
import { CitizenRealtimeProvider } from "@/components/realtime-provider";
import { SessionExpiredDialog } from "@/components/citizen/session-expired-dialog";
import { ADMIN_LOGIN } from "@/lib/admin-paths";

// Khung trang công dân (công khai): header, nội dung, footer. Header đọc URL hiện tại (usePathname) nên nằm trong
// Suspense để các trang vẫn prerender được.
export default function CitizenLayout({ children }: { children: React.ReactNode }) {
  return (
    <CitizenRealtimeProvider>
      <div className="flex min-h-svh flex-col">
        <Suspense fallback={<div className="h-14 border-b" />}>
          <CitizenHeader />
        </Suspense>
        {/* Một hộp thoại đăng nhập lại dùng chung cho mọi trang cần đăng nhập; usePathname nên cũng nằm trong Suspense. */}
        <Suspense fallback={null}>
          <SessionExpiredDialog />
        </Suspense>
        <main className="mx-auto flex w-full max-w-6xl flex-1 flex-col px-4 py-8">{children}</main>
        <footer className="text-muted-foreground border-t">
          <div className="mx-auto flex w-full max-w-6xl flex-wrap items-center justify-between gap-2 px-4 py-4 text-sm">
            <span>Cổng dịch vụ công trực tuyến</span>
            <Link href={ADMIN_LOGIN} className="hover:text-foreground">
              Cán bộ đăng nhập
            </Link>
          </div>
        </footer>
      </div>
    </CitizenRealtimeProvider>
  );
}
