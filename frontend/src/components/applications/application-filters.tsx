"use client";

import { useQuery } from "@tanstack/react-query";

import { DateFilter } from "@/components/activity-logs/activity-log-filters";
import { DataTableFilterSelect } from "@/components/data-table/data-table-filter-select";
import { DataTableSearch } from "@/components/data-table/data-table-search";
import { Button } from "@/components/ui/button";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import { STATUS_FILTER_OPTIONS } from "@/lib/citizen-applications";
import { fetchServiceTypes, SERVICE_TYPES_QUERY_KEY } from "@/lib/service-types";

export const APPLICATION_FILTER_KEYS = ["citizen_q", "status", "service_type_id", "from", "to"] as const;

const SERVICE_FILTER_PAGE = { page: "1", size: "100" };

// Bộ lọc danh sách hồ sơ: người nộp, trạng thái, dịch vụ, khoảng ngày nộp; mọi giá trị nằm trên URL.
// Bộ lọc theo người đang giữ (assignee_id) chưa có: API danh sách cán bộ chỉ dành cho super admin.
export function ApplicationFilters() {
  const { get, setParams } = useTableSearchParams();
  const services = useQuery({
    queryKey: [...SERVICE_TYPES_QUERY_KEY, "filter-options"],
    queryFn: () => fetchServiceTypes(SERVICE_FILTER_PAGE),
    staleTime: 5 * 60_000,
  });
  const hasFilter = APPLICATION_FILTER_KEYS.some((key) => get(key) !== "");

  return (
    <div className="flex flex-wrap items-end gap-2">
      <DataTableSearch param="citizen_q" placeholder="Tên, email hoặc CCCD người nộp…" />
      <DataTableFilterSelect
        param="status"
        label="Lọc theo trạng thái"
        allLabel="Mọi trạng thái"
        options={STATUS_FILTER_OPTIONS}
        ignoreUnknown
      />
      <DataTableFilterSelect
        param="service_type_id"
        label="Lọc theo dịch vụ"
        allLabel="Mọi dịch vụ"
        options={(services.data?.rows ?? []).map((s) => ({ value: String(s.id), label: s.name ?? "" }))}
      />
      <DateFilter label="Nộp từ ngày" value={get("from")} max={get("to")} onChange={(from) => setParams({ from })} />
      <DateFilter label="Nộp đến ngày" value={get("to")} min={get("from")} onChange={(to) => setParams({ to })} />
      {hasFilter && (
        <Button
          variant="ghost"
          onClick={() => setParams(Object.fromEntries(APPLICATION_FILTER_KEYS.map((key) => [key, null])))}
        >
          Xóa bộ lọc
        </Button>
      )}
    </div>
  );
}
