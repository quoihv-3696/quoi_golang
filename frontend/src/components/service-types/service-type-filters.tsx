"use client";

import { useQuery } from "@tanstack/react-query";

import { DataTableFilterSelect } from "@/components/data-table/data-table-filter-select";
import { type SelectOption } from "@/components/form-fields";
import { DEPARTMENTS_QUERY_KEY, fetchDepartments } from "@/lib/departments";
import { fetchServiceCategories, SERVICE_CATEGORIES_QUERY_KEY } from "@/lib/service-categories";

const STATUS_OPTIONS: SelectOption[] = [
  { value: "true", label: "Đang nhận" },
  { value: "false", label: "Đã tắt" },
];

// Lọc theo nhóm (ẩn khi đang ở trang một nhóm), phòng ban (chỉ super admin; manager luôn bị API giới hạn vào phòng
// mình) và trạng thái.
export function ServiceTypeFilters({
  showCategory,
  showDepartment,
}: {
  showCategory: boolean;
  showDepartment: boolean;
}) {
  const categories = useQuery({
    queryKey: SERVICE_CATEGORIES_QUERY_KEY,
    queryFn: fetchServiceCategories,
    enabled: showCategory,
  });
  const departments = useQuery({
    queryKey: [...DEPARTMENTS_QUERY_KEY, "options"],
    queryFn: () => fetchDepartments({ page: "1", size: "100" }),
    enabled: showDepartment,
  });
  return (
    <>
      {showCategory && (
        <DataTableFilterSelect
          param="category_id"
          label="Lọc theo nhóm dịch vụ"
          allLabel="Mọi nhóm"
          options={(categories.data ?? []).map((c) => ({ value: String(c.id), label: c.name ?? "" }))}
        />
      )}
      {showDepartment && (
        <DataTableFilterSelect
          param="department_id"
          label="Lọc theo phòng ban"
          allLabel="Mọi phòng ban"
          options={(departments.data?.rows ?? []).map((d) => ({ value: String(d.id), label: d.name ?? "" }))}
        />
      )}
      <DataTableFilterSelect
        param="is_active"
        label="Lọc theo trạng thái"
        allLabel="Mọi trạng thái"
        options={STATUS_OPTIONS}
      />
    </>
  );
}
