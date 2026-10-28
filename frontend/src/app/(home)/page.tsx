import { Suspense } from "react";

import { ServiceCatalog } from "@/components/citizen/service-catalog";
import { Skeleton } from "@/components/ui/skeleton";

// Trang chủ công dân: giới thiệu ngắn + danh mục dịch vụ công (công khai, không cần đăng nhập).
export default function CitizenHomePage() {
  return (
    <div className="flex flex-col gap-8">
      <section className="flex flex-col gap-2">
        <h1 className="text-2xl font-semibold sm:text-3xl">Dịch vụ công trực tuyến</h1>
        <p className="text-muted-foreground max-w-2xl">
          Tra cứu thủ tục, giấy tờ cần chuẩn bị, thời hạn giải quyết và lệ phí. Đăng nhập bằng số CCCD để nộp và theo
          dõi hồ sơ.
        </p>
      </section>
      {/* Danh mục đọc bộ lọc trên URL (useSearchParams) nên cần Suspense khi bật Cache Components. */}
      <Suspense fallback={<Skeleton className="h-64 w-full rounded-xl" />}>
        <ServiceCatalog />
      </Suspense>
    </div>
  );
}
