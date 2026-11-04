import type { Metadata } from "next";
import { Suspense } from "react";

import { ApplicationDetailView } from "@/components/citizen/application-detail-view";
import { Skeleton } from "@/components/ui/skeleton";

export const metadata: Metadata = { title: "Chi tiết hồ sơ" };

export default function ApplicationDetailPage() {
  return (
    <Suspense fallback={<Skeleton className="h-80 w-full" />}>
      <ApplicationDetailView />
    </Suspense>
  );
}
