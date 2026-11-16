"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { FileText } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";

import { LoadError } from "@/components/citizen/load-error";
import { DataTableFilterSelect } from "@/components/data-table/data-table-filter-select";
import { DataTablePagination } from "@/components/data-table/data-table-pagination";
import { EmptyState } from "@/components/empty-state";
import { PageHeader } from "@/components/page-header";
import { StatusBadge } from "@/components/status-badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useIsSessionExpired } from "@/hooks/use-session-expired";
import { useRequireCitizen } from "@/hooks/use-require-citizen";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import { formatDateTimeMinute } from "@/lib/activity-logs";
import {
  applicationListKey,
  fetchMyApplications,
  parseStatusFilter,
  STATUS_FILTER_OPTIONS,
} from "@/lib/citizen-applications";
import { applicationPath, CITIZEN_APPLICATIONS } from "@/lib/citizen-paths";
import { cn } from "@/lib/utils";

// Trang "Hồ sơ của tôi": khách về đăng nhập (?next= giữ bộ lọc / trang); tài khoản phải đổi mật khẩu sang trang đổi mật
// khẩu trước khi gọi API (sẽ trả 403 password_change_required). Bộ lọc trạng thái, trang và cỡ trang nằm trên URL.
export function MyApplicationsView() {
  const query = useSearchParams().toString();
  const { citizen, guest, error, refetch } = useRequireCitizen(
    query ? `${CITIZEN_APPLICATIONS}?${query}` : CITIZEN_APPLICATIONS,
    { requirePasswordChanged: true, keepOnSessionExpired: true },
  );

  if (citizen) return <MyApplicationsContent citizenId={citizen.id} />;
  if (error && !guest) return <LoadError message={error.message} onRetry={() => void refetch()} />;
  return <Skeleton className="h-64 w-full" />;
}

function MyApplicationsContent({ citizenId }: { citizenId: number }) {
  const { page, size, get, setParams } = useTableSearchParams();
  const status = parseStatusFilter(get("status"));

  const expired = useIsSessionExpired();
  const list = useQuery({
    queryKey: applicationListKey(citizenId, status ?? "", page, size),
    queryFn: () => fetchMyApplications({ page, size, status }),
    retry: false,
    enabled: !expired, // hết phiên: dừng gọi (và tự dừng refetch khi lấy lại focus) tới khi đăng nhập lại
    placeholderData: keepPreviousData,
    refetchOnWindowFocus: "always",
  });
  const data = list.data;
  // keepPreviousData: đang tải bộ lọc / trang mới thì data còn là của lần trước → làm mờ và khóa phân trang.
  const stale = list.isPlaceholderData;

  return (
    <div className="mx-auto flex w-full max-w-4xl flex-col gap-6">
      <PageHeader
        title="Hồ sơ của tôi"
        actions={
          <DataTableFilterSelect
            param="status"
            label="Lọc theo trạng thái"
            allLabel="Tất cả trạng thái"
            options={STATUS_FILTER_OPTIONS}
            ignoreUnknown
          />
        }
      />

      <div aria-busy={stale} className={cn("flex flex-col gap-6 transition-opacity", stale && "opacity-60")}>
        {list.isLoading ? (
          <Skeleton className="h-64 w-full" />
        ) : !data ? (
          <LoadError
            message={list.error?.message ?? "Không tải được danh sách hồ sơ."}
            onRetry={() => void list.refetch()}
          />
        ) : data.data.length === 0 && page > 1 ? (
          <div className="text-muted-foreground flex flex-col items-center gap-3 rounded-xl border border-dashed p-8 text-sm">
            <p>Trang {page} không còn hồ sơ nào.</p>
            <Button variant="outline" size="sm" onClick={() => setParams({ page: null })}>
              Về trang đầu
            </Button>
          </div>
        ) : data.data.length === 0 ? (
          <EmptyState
            icon={FileText}
            title={status ? "Không có hồ sơ nào ở trạng thái này." : "Bạn chưa nộp hồ sơ nào."}
            action={
              !status && (
                <Link href="/" className="text-primary text-sm underline underline-offset-4">
                  Xem danh mục dịch vụ
                </Link>
              )
            }
          />
        ) : (
          <>
            <Card className="py-0">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Mã hồ sơ</TableHead>
                    <TableHead>Dịch vụ</TableHead>
                    <TableHead>Ngày nộp</TableHead>
                    <TableHead>Trạng thái</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {data.data.map((row) => (
                    <TableRow key={row.id}>
                      <TableCell className="font-mono text-xs">
                        {row.code ? (
                          <Link
                            href={applicationPath(row.code)}
                            className="text-primary underline-offset-4 hover:underline"
                          >
                            {row.code}
                          </Link>
                        ) : (
                          "—"
                        )}
                      </TableCell>
                      <TableCell className="whitespace-normal">{row.service_name}</TableCell>
                      <TableCell className="whitespace-nowrap">{formatDateTimeMinute(row.submitted_at)}</TableCell>
                      <TableCell>
                        <StatusBadge status={row.status ?? ""} returned={!!row.returned_at} />
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </Card>
            <DataTablePagination meta={data.meta} disabled={stale} />
          </>
        )}
      </div>
    </div>
  );
}
