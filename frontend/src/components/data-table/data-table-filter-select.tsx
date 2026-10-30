"use client";

import { type SelectOption } from "@/components/form-fields";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useTableSearchParams } from "@/hooks/use-table-search-params";

const ALL = "all";

type DataTableFilterSelectProps = { param: string; label: string; allLabel: string; options: readonly SelectOption[] };

// Bộ lọc ghi vào URL (?param=) như ô tìm kiếm; "Tất cả" xóa tham số.
export function DataTableFilterSelect({ param, label, allLabel, options }: DataTableFilterSelectProps) {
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
