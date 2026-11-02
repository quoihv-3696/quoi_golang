"use client";

import { type SelectOption } from "@/components/form-fields";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useTableSearchParams } from "@/hooks/use-table-search-params";

const ALL = "all";

type DataTableFilterSelectProps = {
  param: string;
  label: string;
  allLabel: string;
  options: readonly SelectOption[];
  // Danh sách cố định mà request đã bỏ giá trị lạ (vd. role, status): giá trị lạ trên URL hiện như "tất cả" cho khớp
  // dữ liệu đang hiện. Không bật cho danh sách tải động (phòng ban…): options có thể chưa tải xong và id vẫn được gửi lọc.
  ignoreUnknown?: boolean;
};

// Bộ lọc ghi vào URL (?param=) như ô tìm kiếm; "Tất cả" xóa tham số.
export function DataTableFilterSelect({ param, label, allLabel, options, ignoreUnknown }: DataTableFilterSelectProps) {
  const { get, setParams } = useTableSearchParams();
  const items = [{ value: ALL, label: allLabel }, ...options];
  const current = get(param);
  const unknown = ignoreUnknown && !options.some((o) => o.value === current);
  const value = !current || unknown ? ALL : current;
  return (
    <Select items={items} value={value} onValueChange={(value) => setParams({ [param]: value === ALL ? null : value })}>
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
