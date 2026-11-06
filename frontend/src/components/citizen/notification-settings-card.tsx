"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId } from "react";
import { toast } from "sonner";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { useIsSessionExpired } from "@/hooks/use-session-expired";
import {
  fetchNotificationSettings,
  notificationSettingsKey,
  type NotificationSettings,
  updateNotificationSettings,
} from "@/lib/citizen-notifications";

// Công tắc nhận email khi có thông báo mới: cập nhật lạc quan ngay, lỗi thì hoàn lại giá trị cũ và báo bằng toast.
export function NotificationSettingsCard({ citizenId }: { citizenId: number }) {
  const queryClient = useQueryClient();
  const switchId = useId();
  const key = notificationSettingsKey(citizenId);
  const expired = useIsSessionExpired();
  const settings = useQuery({ queryKey: key, queryFn: fetchNotificationSettings, retry: false, enabled: !expired });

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
          <div className="flex items-center justify-between gap-4">
            <Label htmlFor={switchId} className="font-normal">
              Nhận email khi có thông báo mới
            </Label>
            <Switch
              id={switchId}
              checked={enabled}
              disabled={update.isPending}
              onCheckedChange={(checked) => update.mutate(checked)}
            />
          </div>
        )}
      </CardContent>
    </Card>
  );
}
