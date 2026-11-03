import type { Metadata } from "next";
import { Suspense } from "react";

import { NotificationsView } from "@/components/citizen/notifications-view";
import { Skeleton } from "@/components/ui/skeleton";

export const metadata: Metadata = { title: "Thông báo" };

export default function CitizenNotificationsPage() {
  // Bộ lọc / trang nằm trên URL (useSearchParams) nên cần Suspense khi bật Cache Components.
  return (
    <Suspense fallback={<Skeleton className="h-64 w-full" />}>
      <NotificationsView />
    </Suspense>
  );
}
