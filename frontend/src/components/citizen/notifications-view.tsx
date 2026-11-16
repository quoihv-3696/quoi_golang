"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { BellOff, CheckCheck } from "lucide-react";
import { useSearchParams } from "next/navigation";

import { LoadError } from "@/components/citizen/load-error";
import { NotificationItem } from "@/components/citizen/notification-item";
import { NotificationSettingsCard } from "@/components/citizen/notification-settings-card";
import { DataTablePagination } from "@/components/data-table/data-table-pagination";
import { EmptyState } from "@/components/empty-state";
import { PageHeader } from "@/components/page-header";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { useNotificationRead } from "@/hooks/use-notification-read";
import { useIsSessionExpired } from "@/hooks/use-session-expired";
import { useRequireCitizen } from "@/hooks/use-require-citizen";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import { fetchNotifications, notificationListKey } from "@/lib/citizen-notifications";
import { CITIZEN_NOTIFICATIONS } from "@/lib/citizen-paths";
import { cn } from "@/lib/utils";

// Trang thông báo: khách về đăng nhập (?next= giữ bộ lọc / trang hiện tại); tài khoản phải đổi mật khẩu sang trang đổi
// mật khẩu trước khi gọi API thông báo (API sẽ trả 403 password_change_required). Bộ lọc "Chưa đọc" (?unread=1), trang
// và cỡ trang nằm trên URL (useTableSearchParams).
export function NotificationsView() {
  const query = useSearchParams().toString();
  const { citizen, guest, error, refetch } = useRequireCitizen(
    query ? `${CITIZEN_NOTIFICATIONS}?${query}` : CITIZEN_NOTIFICATIONS,
    { requirePasswordChanged: true, keepOnSessionExpired: true },
  );

  if (citizen) return <NotificationsContent citizenId={citizen.id} />;
  if (error && !guest) return <LoadError message={error.message} onRetry={() => void refetch()} />;
  return <Skeleton className="h-64 w-full" />;
}

function NotificationsContent({ citizenId }: { citizenId: number }) {
  const { page, size, get, setParams } = useTableSearchParams();
  const unreadOnly = get("unread") === "1";

  const expired = useIsSessionExpired();
  const list = useQuery({
    queryKey: notificationListKey(citizenId, unreadOnly, page, size),
    queryFn: () => fetchNotifications({ page, size, unreadOnly }),
    retry: false,
    enabled: !expired, // hết phiên: dừng gọi (và tự dừng refetch khi lấy lại focus) tới khi đăng nhập lại
    placeholderData: keepPreviousData,
    refetchOnWindowFocus: "always",
  });
  const data = list.data;
  // keepPreviousData: đang tải bộ lọc / trang mới thì data còn là của lần trước → làm mờ và khóa phân trang (số trang
  // lúc này tính theo tổng cũ).
  const stale = list.isPlaceholderData;

  const { markRead, markAll } = useNotificationRead(citizenId);
  const unreadCount = data?.unreadCount ?? 0;

  return (
    <div className="mx-auto flex w-full max-w-3xl flex-col gap-6">
      <PageHeader
        title="Thông báo"
        actions={
          <Button
            variant="outline"
            size="sm"
            disabled={unreadCount === 0 || markAll.isPending}
            onClick={() => markAll.mutate()}
          >
            <CheckCheck />
            Đánh dấu tất cả đã đọc
          </Button>
        }
      />

      <div role="group" aria-label="Lọc thông báo" className="flex gap-2">
        <Button
          variant={unreadOnly ? "outline" : "default"}
          size="sm"
          aria-pressed={!unreadOnly}
          onClick={() => setParams({ unread: null })}
        >
          Tất cả
        </Button>
        <Button
          variant={unreadOnly ? "default" : "outline"}
          size="sm"
          aria-pressed={unreadOnly}
          onClick={() => setParams({ unread: "1" })}
        >
          Chưa đọc{data ? ` (${unreadCount})` : ""}
        </Button>
      </div>

      <div aria-busy={stale} className={cn("flex flex-col gap-6 transition-opacity", stale && "opacity-60")}>
        {list.isLoading ? (
          <Skeleton className="h-64 w-full" />
        ) : !data ? (
          <LoadError message={list.error?.message ?? "Không tải được thông báo."} onRetry={() => void list.refetch()} />
        ) : data.data.length === 0 && page > 1 ? (
          // Trang vượt quá số trang hiện có (vd. đã đọc hết trên trang cuối khi đang lọc chưa đọc).
          <div className="text-muted-foreground flex flex-col items-center gap-3 rounded-xl border border-dashed p-8 text-sm">
            <p>Trang {page} không còn thông báo nào.</p>
            <Button variant="outline" size="sm" onClick={() => setParams({ page: null })}>
              Về trang đầu
            </Button>
          </div>
        ) : data.data.length === 0 ? (
          <EmptyState
            icon={BellOff}
            title={unreadOnly ? "Bạn không có thông báo chưa đọc." : "Bạn chưa có thông báo nào."}
          />
        ) : (
          <>
            <Card className="gap-0 py-0">
              <ul className="divide-y">
                {data.data.map((item) => (
                  <NotificationItem key={item.id} item={item} onRead={(id) => markRead.mutate(id)} />
                ))}
              </ul>
            </Card>
            <DataTablePagination meta={data.meta} disabled={stale} />
          </>
        )}
      </div>

      <NotificationSettingsCard citizenId={citizenId} />
    </div>
  );
}
