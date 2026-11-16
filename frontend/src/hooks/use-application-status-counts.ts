"use client";

import { useQuery } from "@tanstack/react-query";

import {
  ADMIN_APPLICATIONS_QUERY_KEY,
  type ApplicationTab,
  fetchApplicationStatusCounts,
} from "@/lib/admin-applications";
import type { StaffRole } from "@/lib/admin-roles";
import { APPLICATION_STATUSES, type ApplicationStatus } from "@/lib/application-status";

const STALE_MS = 30_000;

// Staff chỉ có tab holding (tab=all bị API từ chối 422); manager / super admin đếm toàn phạm vi.
// Thẻ số liệu dùng cùng tab + status để mở danh sách ra đúng con số đã hiện.
export const countTabFor = (role: StaffRole): ApplicationTab => (role === "staff" ? "holding" : "all");

export type StatusCount = {
  status: ApplicationStatus;
  total: number | undefined;
};

// Một GET /admin/applications/status-counts (GROUP BY status ở backend, đã lọc theo phạm vi của actor) cho cả 5 thẻ.
// Khóa nằm dưới ADMIN_APPLICATIONS_QUERY_KEY nên các invalidateQueries sau thao tác hồ sơ tự làm mới số liệu.
export function useApplicationStatusCounts(role: StaffRole) {
  const tab = countTabFor(role);
  const query = useQuery({
    queryKey: [...ADMIN_APPLICATIONS_QUERY_KEY, "status-counts", tab] as const,
    queryFn: () => fetchApplicationStatusCounts(tab),
    staleTime: STALE_MS,
    retry: false,
  });

  const items: StatusCount[] = APPLICATION_STATUSES.map((status) => ({ status, total: query.data?.[status] }));

  return {
    tab,
    items,
    isLoading: query.isPending,
    isError: query.isError,
    isRetrying: query.isError && query.isFetching,
    retry: () => void query.refetch(),
  };
}
