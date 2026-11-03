"use client";

import { useQuery } from "@tanstack/react-query";
import { Bell } from "lucide-react";
import Link from "next/link";

import { buttonVariants } from "@/components/ui/button";
import { CITIZEN_NOTIFICATIONS } from "@/lib/citizen-paths";
import { fetchUnreadCount, unreadCountKey } from "@/lib/citizen-notifications";

// Chuông thông báo trên header: huy hiệu số chưa đọc (hiển thị tối đa "9+"). Hỏi lại khi tab lấy lại focus và mỗi 60 giây;
// TanStack Query tạm dừng bộ đếm khi tab ẩn (refetchIntervalInBackground mặc định false).
export function NotificationBell({ citizenId }: { citizenId: number }) {
  const { data } = useQuery({
    queryKey: unreadCountKey(citizenId),
    queryFn: fetchUnreadCount,
    retry: false,
    staleTime: 30_000,
    refetchInterval: 60_000,
    refetchOnWindowFocus: "always",
  });
  const unread = data ?? 0;

  return (
    <Link
      href={CITIZEN_NOTIFICATIONS}
      aria-label={`Thông báo, ${unread} chưa đọc`}
      className={buttonVariants({ variant: "ghost", size: "icon-sm", className: "relative" })}
    >
      <Bell />
      {unread > 0 && (
        <span
          aria-hidden
          className="bg-destructive absolute -top-0.5 -right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full px-1 text-[10px] leading-none font-medium text-white tabular-nums"
        >
          {unread > 9 ? "9+" : unread}
        </span>
      )}
    </Link>
  );
}
