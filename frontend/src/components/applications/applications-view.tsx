"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";

import { ApplicationFilters, APPLICATION_FILTER_KEYS } from "@/components/applications/application-filters";
import { applicationColumns } from "@/components/applications/application-columns";
import { ExportApplicationsButton } from "@/components/applications/export-applications-button";
import { ApplicationsTabs } from "@/components/applications/applications-tabs";
import { DataTable } from "@/components/data-table/data-table";
import { Skeleton } from "@/components/ui/skeleton";
import { useCurrentAdmin } from "@/hooks/use-current-admin";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import {
  adminApplicationListKey,
  type ApplicationTab,
  fetchAdminApplications,
  resolveTab,
  tabsFor,
} from "@/lib/admin-applications";
import type { StaffRole } from "@/lib/admin-roles";

// Chu kỳ tự tải lại danh sách (chỉ khi tab đang hiện) để thấy hồ sơ mới được chuyển tới.
const REFETCH_MS = 20_000;

const EMPTY_MESSAGES: Record<ApplicationTab, string> = {
  holding: "Bạn chưa có hồ sơ nào đang xử lý.",
  handled: "Bạn chưa xử lý hồ sơ nào.",
  all: "Chưa có hồ sơ nào trong phạm vi của bạn.",
};

// Danh sách hồ sơ của cán bộ: tab theo vai trò, lọc, phân trang; mọi trạng thái nằm trên URL.
export function ApplicationsView() {
  const { data: admin } = useCurrentAdmin();
  if (!admin) return <Skeleton className="h-80 w-full" />;
  return <ApplicationsTable role={admin.role} />;
}

function ApplicationsTable({ role }: { role: StaffRole }) {
  const { params, get } = useTableSearchParams();
  const tab = resolveTab(get("tab"), role);
  const filtered = APPLICATION_FILTER_KEYS.some((key) => get(key) !== "");
  const applications = useQuery({
    queryKey: adminApplicationListKey(params, tab),
    queryFn: () => fetchAdminApplications(params, tab),
    placeholderData: keepPreviousData,
    refetchInterval: REFETCH_MS, // mặc định không chạy khi tab ẩn
    refetchOnWindowFocus: "always",
  });

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <ApplicationsTabs tabs={tabsFor(role)} current={tab} />
        {role !== "staff" && <ExportApplicationsButton params={params} role={role} />}
      </div>
      <ApplicationFilters />
      {applications.error && <p className="text-destructive text-sm">{applications.error.message}</p>}
      <DataTable
        columns={applicationColumns(tab)}
        rows={applications.data?.rows}
        rowKey={(row) => row.id ?? 0}
        meta={applications.data?.meta}
        isLoading={applications.isLoading}
        emptyMessage={filtered ? "Không có hồ sơ nào khớp bộ lọc." : EMPTY_MESSAGES[tab]}
      />
    </div>
  );
}
