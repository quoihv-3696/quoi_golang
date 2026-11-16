import { Suspense } from "react";

import { HomeHero } from "@/components/citizen/home-hero";
import { ServiceCatalog } from "@/components/citizen/service-catalog";
import { Skeleton } from "@/components/ui/skeleton";

// Trang chủ công dân: hero + ô tìm + danh mục dịch vụ công (công khai, không cần đăng nhập).
export default function CitizenHomePage() {
  return (
    <div className="flex flex-col gap-8">
      {/* Hero và danh mục đọc bộ lọc trên URL (useSearchParams) nên cần Suspense khi bật Cache Components. */}
      <Suspense fallback={<Skeleton className="h-52 w-full rounded-2xl" />}>
        <HomeHero />
      </Suspense>
      <Suspense fallback={<Skeleton className="h-64 w-full rounded-xl" />}>
        <ServiceCatalog />
      </Suspense>
    </div>
  );
}
