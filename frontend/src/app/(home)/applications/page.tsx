import type { Metadata } from "next";
import { Suspense } from "react";

import { MyApplicationsView } from "@/components/citizen/my-applications-view";
import { Skeleton } from "@/components/ui/skeleton";

export const metadata: Metadata = { title: "Hồ sơ của tôi" };

export default function MyApplicationsPage() {
  // Bộ lọc / trang nằm trên URL (useSearchParams) nên cần Suspense khi bật Cache Components.
  return (
    <Suspense fallback={<Skeleton className="h-64 w-full" />}>
      <MyApplicationsView />
    </Suspense>
  );
}
