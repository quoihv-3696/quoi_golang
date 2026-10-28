import { Suspense } from "react";

import { ServiceDetailView } from "@/components/citizen/service-detail-view";
import { Skeleton } from "@/components/ui/skeleton";

// Chi tiết một dịch vụ công (công khai).
export default function ServiceDetailPage() {
  return (
    <Suspense fallback={<Skeleton className="h-80 w-full rounded-xl" />}>
      <ServiceDetailView />
    </Suspense>
  );
}
