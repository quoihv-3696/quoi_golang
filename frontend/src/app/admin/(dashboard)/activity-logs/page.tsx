"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";

import { ActivityLogFilters } from "@/components/activity-logs/activity-log-filters";
import { PurgeActivityLogsDialog } from "@/components/activity-logs/purge-activity-logs-dialog";
import { DataTable, type DataTableColumn } from "@/components/data-table/data-table";
import { Badge } from "@/components/ui/badge";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import {
  ACTIVITY_LOGS_QUERY_KEY,
  type ActivityLog,
  fetchActivityActions,
  fetchActivityLogs,
  formatDateTime,
} from "@/lib/activity-logs";

const ACTOR_TYPE_LABELS: Record<string, string> = { staff: "Cán bộ", citizen: "Công dân" };

// Nhật ký hoạt động (chỉ super admin): lọc theo hành động / loại tài khoản / tên / khoảng ngày, xóa log cũ.
export default function ActivityLogsPage() {
  const { params } = useTableSearchParams();
  const actions = useQuery({
    queryKey: [...ACTIVITY_LOGS_QUERY_KEY, "actions"],
    queryFn: fetchActivityActions,
    staleTime: Infinity,
  });
  const logs = useQuery({
    queryKey: [...ACTIVITY_LOGS_QUERY_KEY, "list", params],
    queryFn: () => fetchActivityLogs(params),
    placeholderData: keepPreviousData,
  });
  const labels = new Map(actions.data?.map((a) => [a.code, a.label]));

  const columns: DataTableColumn<ActivityLog>[] = [
    {
      id: "time",
      header: "Thời gian",
      cell: (row) => formatDateTime(row.created_at),
      className: "whitespace-nowrap",
    },
    {
      id: "action",
      header: "Hành động",
      cell: (row) => (
        <Badge variant={row.action?.endsWith("_failed") ? "destructive" : "secondary"}>
          {labels.get(row.action ?? "") ?? row.action}
        </Badge>
      ),
    },
    { id: "actor", header: "Người thực hiện", cell: (row) => <Actor row={row} /> },
    { id: "description", header: "Mô tả", cell: (row) => row.description, className: "whitespace-normal" },
    {
      id: "ip",
      header: "IP",
      cell: (row) => row.ip_address ?? "—",
      className: "text-muted-foreground font-mono text-xs",
    },
  ];

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <ActivityLogFilters actions={actions.data ?? []} />
        <PurgeActivityLogsDialog />
      </div>
      {logs.error && <p className="text-destructive text-sm">{logs.error.message}</p>}
      {actions.error && (
        <p className="text-muted-foreground text-sm">
          {actions.error.message} Tạm chưa lọc được theo hành động, cột Hành động hiển thị mã gốc.
        </p>
      )}
      <DataTable
        columns={columns}
        rows={logs.data?.rows}
        rowKey={(row) => row.id ?? 0}
        meta={logs.data?.meta}
        isLoading={logs.isLoading}
        emptyMessage="Không có nhật ký nào khớp bộ lọc."
      />
    </div>
  );
}

// Người thực hiện: tên kèm loại tài khoản; không xác định được (vd. đăng nhập sai) thì ghi rõ.
function Actor({ row }: { row: ActivityLog }) {
  if (!row.actor_type) return <span className="text-muted-foreground">Không xác định</span>;
  return (
    <div className="flex flex-col">
      <span>{row.actor_name ?? `#${row.actor_id}`}</span>
      <span className="text-muted-foreground text-xs">{ACTOR_TYPE_LABELS[row.actor_type] ?? row.actor_type}</span>
    </div>
  );
}
