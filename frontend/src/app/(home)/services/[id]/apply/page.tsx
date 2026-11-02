import { Suspense } from "react";

import { ApplyView } from "@/components/citizen/apply-view";
import { Skeleton } from "@/components/ui/skeleton";

// Nộp hồ sơ cho một dịch vụ công (cần đăng nhập công dân).
export default function ApplyPage() {
  return (
    <Suspense fallback={<Skeleton className="h-80 w-full rounded-xl" />}>
      <ApplyView />
    </Suspense>
  );
}
