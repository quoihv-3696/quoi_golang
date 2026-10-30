"use client";

import { useQuery } from "@tanstack/react-query";

import { type SelectOption } from "@/components/form-fields";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import { DEPARTMENTS_QUERY_KEY, fetchDepartments } from "@/lib/departments";
import { fetchServiceCategories, SERVICE_CATEGORIES_QUERY_KEY } from "@/lib/service-categories";

const ALL = "all";

type FilterSelectProps = { param: string; label: string; allLabel: string; options: readonly SelectOption[] };

// Bộ lọc ghi vào URL (?param=) như ô tìm kiếm; "Tất cả" xóa tham số.
function FilterSelect({ param, label, allLabel, options }: FilterSelectProps) {
  const { get, setParams } = useTableSearchParams();
  const items = [{ value: ALL, label: allLabel }, ...options];
  return (
    <Select
      items={items}
      value={get(param) || ALL}
      onValueChange={(value) => setParams({ [param]: value === ALL ? null : value })}
    >
      <SelectTrigger className="w-44" aria-label={label}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {items.map((item) => (
          <SelectItem key={item.value} value={item.value}>
            {item.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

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
        <FilterSelect
          param="category_id"
          label="Lọc theo nhóm dịch vụ"
          allLabel="Mọi nhóm"
          options={(categories.data ?? []).map((c) => ({ value: String(c.id), label: c.name ?? "" }))}
        />
      )}
      {showDepartment && (
        <FilterSelect
          param="department_id"
          label="Lọc theo phòng ban"
          allLabel="Mọi phòng ban"
          options={(departments.data?.rows ?? []).map((d) => ({ value: String(d.id), label: d.name ?? "" }))}
        />
      )}
      <FilterSelect param="is_active" label="Lọc theo trạng thái" allLabel="Mọi trạng thái" options={STATUS_OPTIONS} />
    </>
  );
}
