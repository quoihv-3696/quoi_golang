"use client";

import { useId } from "react";

import { DataTableSearch } from "@/components/data-table/data-table-search";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import type { ActivityAction } from "@/lib/activity-logs";

// Giá trị "Tất cả" của ô chọn; không gửi lên API.
const ALL = "all";
const FILTER_KEYS = ["q", "action", "actor_type", "from", "to"] as const;

const ACTOR_TYPE_OPTIONS = [
  { value: ALL, label: "Mọi loại tài khoản" },
  { value: "staff", label: "Cán bộ" },
  { value: "citizen", label: "Công dân" },
];

type Option = { value: string; label: string };

// Bộ lọc nhật ký: mọi giá trị nằm trên URL (giữ khi F5 / chia sẻ link), đổi bộ lọc thì về trang 1.
export function ActivityLogFilters({ actions }: { actions: readonly ActivityAction[] }) {
  const { get, setParams } = useTableSearchParams();
  const actionOptions = [
    { value: ALL, label: "Mọi hành động" },
    ...actions.map((a) => ({ value: a.code, label: a.label })),
  ];
  const hasFilter = FILTER_KEYS.some((key) => get(key) !== "");

  return (
    <div className="flex flex-wrap items-end gap-2">
      <DataTableSearch placeholder="Tên người thực hiện…" />
      <FilterSelect
        label="Hành động"
        value={get("action")}
        options={actionOptions}
        onChange={(action) => setParams({ action })}
      />
      <FilterSelect
        label="Loại tài khoản"
        value={get("actor_type")}
        options={ACTOR_TYPE_OPTIONS}
        onChange={(actorType) => setParams({ actor_type: actorType })}
      />
      <DateFilter label="Từ ngày" value={get("from")} max={get("to")} onChange={(from) => setParams({ from })} />
      <DateFilter label="Đến ngày" value={get("to")} min={get("from")} onChange={(to) => setParams({ to })} />
      {hasFilter && (
        <Button variant="ghost" onClick={() => setParams(Object.fromEntries(FILTER_KEYS.map((key) => [key, null])))}>
          Xóa bộ lọc
        </Button>
      )}
    </div>
  );
}

type FilterSelectProps = {
  label: string;
  value: string;
  options: readonly Option[];
  onChange: (value: string | null) => void;
};

function FilterSelect({ label, value, options, onChange }: FilterSelectProps) {
  return (
    <Select
      items={options}
      value={value || ALL}
      onValueChange={(next) => onChange(next === ALL ? null : (next as string))}
    >
      <SelectTrigger className="w-44" aria-label={label}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {options.map((option) => (
          <SelectItem key={option.value} value={option.value}>
            {option.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

type DateFilterProps = {
  label: string;
  value: string;
  min?: string;
  max?: string;
  onChange: (value: string | null) => void;
};

export function DateFilter({ label, value, min, max, onChange }: DateFilterProps) {
  const id = useId();
  return (
    <div className="flex flex-col gap-1">
      <Label htmlFor={id} className="text-muted-foreground text-xs">
        {label}
      </Label>
      <Input
        id={id}
        type="date"
        value={value}
        min={min || undefined}
        max={max || undefined}
        onChange={(event) => onChange(event.target.value || null)}
        className="w-40"
      />
    </div>
  );
}
