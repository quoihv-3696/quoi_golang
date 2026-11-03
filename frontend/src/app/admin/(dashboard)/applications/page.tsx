import { Suspense } from "react";

import { ApplicationsView } from "@/components/applications/applications-view";
import { Skeleton } from "@/components/ui/skeleton";

// useSearchParams (tab, bộ lọc, trang trên URL) cần nằm trong Suspense.
export default function AdminApplicationsPage() {
  return (
    <Suspense fallback={<Skeleton className="h-80 w-full" />}>
      <ApplicationsView />
    </Suspense>
  );
}
