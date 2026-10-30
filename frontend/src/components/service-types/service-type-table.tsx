"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useRouter } from "next/navigation";

import { DataTable } from "@/components/data-table/data-table";
import { DataTableSearch } from "@/components/data-table/data-table-search";
import { serviceTypeColumns } from "@/components/service-types/service-type-columns";
import { ServiceTypeFilters } from "@/components/service-types/service-type-filters";
import { servicePath } from "@/components/service-types/service-type-paths";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import { fetchServiceTypes, SERVICE_TYPES_QUERY_KEY } from "@/lib/service-types";

type ServiceTypeTableProps = {
  // Có categoryId = bảng dịch vụ của một nhóm (khóa category_id, ẩn lọc / cột nhóm); không có = danh sách phẳng.
  categoryId?: number;
  isSuperAdmin: boolean;
  emptyMessage: string;
};

// Tìm kiếm + bộ lọc + bảng dịch vụ, trạng thái nằm trên URL. Manager luôn bị API giới hạn vào phòng mình.
export function ServiceTypeTable({ categoryId, isSuperAdmin, emptyMessage }: ServiceTypeTableProps) {
  const router = useRouter();
  const { params } = useTableSearchParams();
  const query = categoryId ? { ...params, category_id: String(categoryId) } : params;
  // Đang tìm / lọc mà rỗng thì báo theo bộ lọc, không báo "chưa có dịch vụ".
  const filtered = Object.entries(params).some(([key, value]) => key !== "page" && key !== "size" && Boolean(value));
  const services = useQuery({
    queryKey: [...SERVICE_TYPES_QUERY_KEY, "list", query],
    queryFn: () => fetchServiceTypes(query),
    placeholderData: keepPreviousData,
  });

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <DataTableSearch placeholder="Tìm theo mã hoặc tên…" />
        <ServiceTypeFilters showCategory={!categoryId} showDepartment={isSuperAdmin} />
      </div>
      {services.error && <p className="text-destructive text-sm">{services.error.message}</p>}
      <DataTable
        columns={serviceTypeColumns(!categoryId)}
        rows={services.data?.rows}
        rowKey={(s) => s.id ?? 0}
        meta={services.data?.meta}
        isLoading={services.isLoading}
        onRowClick={(s) => router.push(servicePath(s.category?.id ?? 0, s.id ?? 0))}
        emptyMessage={filtered ? "Không có dịch vụ phù hợp với bộ lọc." : emptyMessage}
      />
    </div>
  );
}
