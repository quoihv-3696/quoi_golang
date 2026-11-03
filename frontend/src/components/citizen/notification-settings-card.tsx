"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import {
  fetchNotificationSettings,
  notificationSettingsKey,
  type NotificationSettings,
  updateNotificationSettings,
} from "@/lib/citizen-notifications";
import { cn } from "@/lib/utils";

// Công tắc nhận email khi có thông báo mới: cập nhật lạc quan ngay, lỗi thì hoàn lại giá trị cũ và báo bằng toast.
export function NotificationSettingsCard({ citizenId }: { citizenId: number }) {
  const queryClient = useQueryClient();
  const key = notificationSettingsKey(citizenId);
  const settings = useQuery({ queryKey: key, queryFn: fetchNotificationSettings, retry: false });

  const update = useMutation({
    mutationFn: updateNotificationSettings,
    onMutate: async (emailEnabled) => {
      await queryClient.cancelQueries({ queryKey: key });
      const previous = queryClient.getQueryData<NotificationSettings>(key);
      queryClient.setQueryData<NotificationSettings>(key, { email_enabled: emailEnabled });
      return { previous };
    },
    onError: (err, _value, context) => {
      if (context?.previous) queryClient.setQueryData(key, context.previous);
      toast.error(err.message);
    },
    onSuccess: (saved) => queryClient.setQueryData(key, saved),
  });

  const enabled = settings.data?.email_enabled;

  return (
    <Card>
      <CardHeader>
        <CardTitle>Cài đặt thông báo</CardTitle>
        <CardDescription>Email được gửi tới địa chỉ email của tài khoản bạn.</CardDescription>
      </CardHeader>
      <CardContent>
        {settings.isLoading ? (
          <Skeleton className="h-6 w-64" />
        ) : enabled === undefined ? (
          <p className="text-destructive text-sm">{settings.error?.message ?? "Không tải được cài đặt thông báo."}</p>
        ) : (
          <label className="flex items-center justify-between gap-4 text-sm">
            <span id="email-notifications-label">Nhận email khi có thông báo mới</span>
            <button
              type="button"
              role="switch"
              aria-checked={enabled}
              aria-labelledby="email-notifications-label"
              disabled={update.isPending}
              onClick={() => update.mutate(!enabled)}
              className={cn(
                "focus-visible:ring-ring/50 relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors outline-none focus-visible:ring-3 disabled:opacity-60",
                enabled ? "bg-primary" : "bg-input",
              )}
            >
              <span
                className={cn(
                  "bg-background block size-4 rounded-full shadow transition-transform",
                  enabled ? "translate-x-4.5" : "translate-x-0.5",
                )}
              />
            </button>
          </label>
        )}
      </CardContent>
    </Card>
  );
}
