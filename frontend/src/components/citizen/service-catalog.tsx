"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { SearchX } from "lucide-react";

import { ServiceCard } from "@/components/citizen/service-card";
import { ServiceCategoryCards } from "@/components/citizen/service-category-cards";
import { EmptyState } from "@/components/empty-state";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import { fetchCategories, fetchServices, SERVICE_CATALOG_QUERY_KEY } from "@/lib/service-catalog";

// Danh mục dịch vụ trên trang chủ: đọc tìm kiếm (?q=, ô tìm ở hero) và nhóm (?category_id=, thẻ danh mục), hiển thị theo từng nhóm.
// Bộ lọc nằm trên URL nên F5 / chia sẻ link giữ nguyên.
export function ServiceCatalog() {
  const { get, setParams } = useTableSearchParams();
  const params = { q: get("q"), category_id: get("category_id") };
  const categories = useQuery({
    queryKey: [...SERVICE_CATALOG_QUERY_KEY, "categories"],
    queryFn: fetchCategories,
    staleTime: Infinity,
  });
  const services = useQuery({
    queryKey: [...SERVICE_CATALOG_QUERY_KEY, "services", params],
    queryFn: () => fetchServices(params),
    placeholderData: keepPreviousData,
  });
  const filtered = params.q !== "" || params.category_id !== "";
  const groups = (categories.data ?? [])
    .map((category) => ({
      category,
      services: (services.data?.data ?? []).filter((s) => s.category.id === category.id),
    }))
    .filter((group) => group.services.length > 0);

  return (
    <div className="flex flex-col gap-6">
      <ServiceCategoryCards
        categories={categories.data ?? []}
        selected={params.category_id}
        onSelect={(id) => setParams({ category_id: id })}
      />

      {services.isLoading || categories.isLoading ? (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {Array.from({ length: 6 }, (_, i) => (
            <Skeleton key={i} className="h-32 w-full rounded-xl" />
          ))}
        </div>
      ) : services.error || categories.error ? (
        <p className="text-destructive text-sm">Không tải được danh mục dịch vụ, vui lòng thử lại.</p>
      ) : groups.length === 0 ? (
        <EmptyState
          icon={SearchX}
          title="Không tìm thấy dịch vụ phù hợp."
          description={filtered ? "Thử đổi từ khóa hoặc bỏ bộ lọc nhóm." : undefined}
          action={
            filtered && (
              <Button variant="outline" size="sm" onClick={() => setParams({ q: null, category_id: null })}>
                Xem tất cả dịch vụ
              </Button>
            )
          }
        />
      ) : (
        groups.map(({ category, services: items }) => (
          <section key={category.id} className="flex flex-col gap-3" aria-labelledby={`category-${category.id}`}>
            <h2 id={`category-${category.id}`} className="text-lg font-semibold">
              {category.name} <span className="text-muted-foreground text-sm font-normal">({items.length})</span>
            </h2>
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {items.map((service) => (
                <ServiceCard key={service.id} service={service} />
              ))}
            </div>
          </section>
        ))
      )}
    </div>
  );
}
