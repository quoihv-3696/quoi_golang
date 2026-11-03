"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { CheckCheck, ChevronLeft, ChevronRight } from "lucide-react";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect } from "react";

import { LoadError } from "@/components/citizen/load-error";
import { NotificationItem } from "@/components/citizen/notification-item";
import { NotificationSettingsCard } from "@/components/citizen/notification-settings-card";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { useNotificationRead } from "@/hooks/use-notification-read";
import { useRequireCitizen } from "@/hooks/use-require-citizen";
import { fetchNotifications, notificationListKey, NOTIFICATIONS_PAGE_SIZE } from "@/lib/citizen-notifications";
import { CITIZEN_NOTIFICATIONS, CITIZEN_PASSWORD } from "@/lib/citizen-paths";
import { cn } from "@/lib/utils";

// notificationsHref là /notifications kèm query hiện có: dùng cho ?next= (đăng nhập xong về đúng bộ lọc / trang) và
// khi đổi bộ lọc / trang.
function notificationsHref(params: URLSearchParams) {
  const query = params.toString();
  return query ? `${CITIZEN_NOTIFICATIONS}?${query}` : CITIZEN_NOTIFICATIONS;
}

// Trang thông báo: khách về đăng nhập; tài khoản phải đổi mật khẩu sang trang đổi mật khẩu trước khi gọi API thông báo
// (API sẽ trả 403 password_change_required). Bộ lọc "Chưa đọc" (?unread=1) và trang (?page=) nằm trên URL.
export function NotificationsView() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { citizen, guest, error, refetch } = useRequireCitizen(notificationsHref(searchParams));
  const mustChange = citizen?.must_change_password ?? false;

  useEffect(() => {
    if (mustChange) router.replace(CITIZEN_PASSWORD);
  }, [mustChange, router]);

  if (citizen && !mustChange) return <NotificationsContent citizenId={citizen.id} />;
  if (error && !guest) return <LoadError message={error.message} onRetry={() => void refetch()} />;
  return <Skeleton className="h-64 w-full" />;
}

function NotificationsContent({ citizenId }: { citizenId: number }) {
  const router = useRouter();
  const searchParams = useSearchParams();
  const unreadOnly = searchParams.get("unread") === "1";
  const pageParam = Number(searchParams.get("page"));
  const page = Number.isInteger(pageParam) && pageParam > 0 ? Math.min(pageParam, 100_000) : 1;

  function navigate(patch: { unread?: boolean; page?: number }) {
    const next = new URLSearchParams(searchParams.toString());
    if (patch.unread !== undefined) {
      if (patch.unread) next.set("unread", "1");
      else next.delete("unread");
    }
    if (patch.page && patch.page > 1) next.set("page", String(patch.page));
    else next.delete("page");
    router.replace(notificationsHref(next), { scroll: false });
  }

  const list = useQuery({
    queryKey: notificationListKey(citizenId, unreadOnly, page),
    queryFn: () => fetchNotifications({ page, unreadOnly }),
    retry: false,
    placeholderData: keepPreviousData,
    refetchOnWindowFocus: "always",
  });
  const data = list.data;
  // keepPreviousData: đang tải bộ lọc / trang mới thì data còn là của lần trước → làm mờ và khóa phân trang (totalPages
  // lúc này tính theo tổng cũ).
  const stale = list.isPlaceholderData;

  const { markRead, markAll } = useNotificationRead(citizenId);

  const total = data?.meta.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / (data?.meta.size ?? NOTIFICATIONS_PAGE_SIZE)));
  const unreadCount = data?.unreadCount ?? 0;

  return (
    <div className="mx-auto flex w-full max-w-3xl flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold">Thông báo</h1>
        <Button
          variant="outline"
          size="sm"
          disabled={unreadCount === 0 || markAll.isPending}
          onClick={() => markAll.mutate()}
        >
          <CheckCheck />
          Đánh dấu tất cả đã đọc
        </Button>
      </div>

      <div role="group" aria-label="Lọc thông báo" className="flex gap-2">
        <Button
          variant={unreadOnly ? "outline" : "default"}
          size="sm"
          aria-pressed={!unreadOnly}
          onClick={() => navigate({ unread: false })}
        >
          Tất cả
        </Button>
        <Button
          variant={unreadOnly ? "default" : "outline"}
          size="sm"
          aria-pressed={unreadOnly}
          onClick={() => navigate({ unread: true })}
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
            <Button variant="outline" size="sm" onClick={() => navigate({ page: 1 })}>
              Về trang đầu
            </Button>
          </div>
        ) : data.data.length === 0 ? (
          <p className="text-muted-foreground rounded-xl border border-dashed p-8 text-center text-sm">
            {unreadOnly ? "Bạn không có thông báo chưa đọc." : "Bạn chưa có thông báo nào."}
          </p>
        ) : (
          <>
            <Card className="gap-0 py-0">
              <ul className="divide-y">
                {data.data.map((item) => (
                  <NotificationItem key={item.id} item={item} onRead={(id) => markRead.mutate(id)} />
                ))}
              </ul>
            </Card>
            <div className="flex items-center justify-between gap-2 text-sm">
              <Button
                variant="outline"
                size="sm"
                disabled={stale || page <= 1}
                onClick={() => navigate({ page: page - 1 })}
              >
                <ChevronLeft />
                Trước
              </Button>
              <span className="tabular-nums">
                Trang {page} / {totalPages}
              </span>
              <Button
                variant="outline"
                size="sm"
                disabled={stale || page >= totalPages}
                onClick={() => navigate({ page: page + 1 })}
              >
                Sau
                <ChevronRight />
              </Button>
            </div>
          </>
        )}
      </div>

      <NotificationSettingsCard citizenId={citizenId} />
    </div>
  );
}
