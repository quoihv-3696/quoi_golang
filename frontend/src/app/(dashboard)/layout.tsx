import { Suspense } from "react";

import { DashboardShell, ShellSkeleton } from "@/components/dashboard-shell";

// Shell đọc URL hiện tại (usePathname) nên phải nằm trong Suspense để các route động vẫn prerender được.
export default function DashboardLayout({ children }: { children: React.ReactNode }) {
  return (
    <Suspense fallback={<ShellSkeleton />}>
      <DashboardShell>{children}</DashboardShell>
    </Suspense>
  );
}
