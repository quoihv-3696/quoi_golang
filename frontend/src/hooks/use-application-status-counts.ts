"use client";

import { useQueries } from "@tanstack/react-query";

import { ADMIN_APPLICATIONS_QUERY_KEY, type ApplicationTab, fetchAdminApplications } from "@/lib/admin-applications";
import type { StaffRole } from "@/lib/admin-roles";
import { APPLICATION_STATUSES, type ApplicationStatus } from "@/lib/application-status";

const STALE_MS = 30_000;

// Staff chỉ có tab holding (tab=all bị API từ chối 422); manager / super admin đếm toàn phạm vi.
// Thẻ số liệu dùng cùng tab + status để mở danh sách ra đúng con số đã hiện.
export const countTabFor = (role: StaffRole): ApplicationTab => (role === "staff" ? "holding" : "all");

export type StatusCount = {
  status: ApplicationStatus;
  total: number | undefined;
  isLoading: boolean;
  isError: boolean;
};

// Mỗi trạng thái một GET size=1 lấy meta.total (đã lọc theo phạm vi của actor). Khóa nằm dưới
// ADMIN_APPLICATIONS_QUERY_KEY nên các invalidateQueries sau thao tác hồ sơ tự làm mới số liệu.
export function useApplicationStatusCounts(role: StaffRole) {
  const tab = countTabFor(role);
  const queries = useQueries({
    queries: APPLICATION_STATUSES.map((status) => ({
      queryKey: [...ADMIN_APPLICATIONS_QUERY_KEY, "status-count", tab, status] as const,
      queryFn: () => fetchAdminApplications({ page: "1", size: "1", status }, tab).then((r) => r.meta.total),
      staleTime: STALE_MS,
      retry: false,
    })),
  });

  const items: StatusCount[] = APPLICATION_STATUSES.map((status, i) => ({
    status,
    total: queries[i].data,
    isLoading: queries[i].isPending,
    isError: queries[i].isError,
  }));
  const hasError = items.some((item) => item.isError);
  const isRetrying = queries.some((q) => q.isError && q.isFetching);

  // Chỉ tải lại các query đang lỗi.
  const retryFailed = () => queries.forEach((q) => q.isError && void q.refetch());

  return { tab, items, hasError, isRetrying, retryFailed };
}
