"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";

import { ServiceCard } from "@/components/citizen/service-card";
import { DataTableSearch } from "@/components/data-table/data-table-search";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import { fetchCategories, fetchServices, SERVICE_CATALOG_QUERY_KEY } from "@/lib/service-catalog";

// Danh mục dịch vụ trên trang chủ: tìm theo tên / mã (?q=), lọc theo nhóm (?category_id=), hiển thị theo từng nhóm.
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
      <div className="flex flex-col gap-3">
        <DataTableSearch placeholder="Tìm dịch vụ theo tên hoặc mã…" />
        <div className="flex flex-wrap gap-2" role="group" aria-label="Lọc theo nhóm dịch vụ">
          <Button
            size="sm"
            variant={params.category_id === "" ? "default" : "outline"}
            aria-pressed={params.category_id === ""}
            onClick={() => setParams({ category_id: null })}
          >
            Tất cả
          </Button>
          {categories.data?.map((category) => (
            <Button
              key={category.id}
              size="sm"
              variant={params.category_id === String(category.id) ? "default" : "outline"}
              aria-pressed={params.category_id === String(category.id)}
              onClick={() => setParams({ category_id: category.id })}
            >
              {category.name}
            </Button>
          ))}
        </div>
      </div>

      {services.isLoading || categories.isLoading ? (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {Array.from({ length: 6 }, (_, i) => (
            <Skeleton key={i} className="h-32 w-full rounded-xl" />
          ))}
        </div>
      ) : services.error || categories.error ? (
        <p className="text-destructive text-sm">Không tải được danh mục dịch vụ, vui lòng thử lại.</p>
      ) : groups.length === 0 ? (
        <div className="text-muted-foreground flex flex-col items-start gap-2 text-sm">
          <p>Không tìm thấy dịch vụ phù hợp.</p>
          {filtered && (
            <Button variant="outline" size="sm" onClick={() => setParams({ q: null, category_id: null })}>
              Xem tất cả dịch vụ
            </Button>
          )}
        </div>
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
