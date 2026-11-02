"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { KeyRound, Pencil } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { toast } from "sonner";

import { LoadError } from "@/components/citizen/load-error";
import { ProfileForm } from "@/components/citizen/profile-form";
import { RecentApplications } from "@/components/citizen/recent-applications";
import { Button, buttonVariants } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { GENDER_OPTIONS } from "@/components/users/citizen-schema";
import { staleDescription } from "@/components/users/form-errors";
import { InfoList } from "@/components/users/info-list";
import { CURRENT_CITIZEN_QUERY_KEY } from "@/hooks/use-current-citizen";
import { useRequireCitizen } from "@/hooks/use-require-citizen";
import { formatDate, formatDateTimeMinute } from "@/lib/activity-logs";
import type { ApiError } from "@/lib/api-client";
import { CITIZEN_PASSWORD, CITIZEN_PROFILE } from "@/lib/citizen-paths";
import { type CitizenProfile, citizenProfileKey, fetchCitizenProfile } from "@/lib/citizen-profile";

const genderLabel = (gender: string | undefined) => GENDER_OPTIONS.find((o) => o.value === gender)?.label;

// Trang hồ sơ cá nhân: khách về đăng nhập; tài khoản phải đổi mật khẩu (cờ must_change_password của /api/me) được
// chuyển sang trang đổi mật khẩu trước khi gọi API hồ sơ (API đó sẽ trả 403 password_change_required).
export function ProfileView() {
  const router = useRouter();
  const { citizen, guest, error, refetch } = useRequireCitizen(CITIZEN_PROFILE);
  const mustChange = citizen?.must_change_password ?? false;

  useEffect(() => {
    if (mustChange) router.replace(CITIZEN_PASSWORD);
  }, [mustChange, router]);

  if (citizen && !mustChange) return <ProfileContent citizenId={citizen.id} />;
  if (error && !guest) return <LoadError message={error.message} onRetry={() => void refetch()} />;
  return <Skeleton className="h-64 w-full" />;
}

function ProfileContent({ citizenId }: { citizenId: number }) {
  const queryClient = useQueryClient();
  const key = citizenProfileKey(citizenId);
  const profile = useQuery({ queryKey: key, queryFn: fetchCitizenProfile, retry: false });
  const [editing, setEditing] = useState(false);
  // Tăng khi cần dựng lại form từ dữ liệu mới (409 stale_update).
  const [formVersion, setFormVersion] = useState(0);

  async function handleSaved(saved: CitizenProfile) {
    queryClient.setQueryData(key, saved);
    setEditing(false);
    // Tên trên header lấy từ /me nên phải tải lại.
    await queryClient.invalidateQueries({ queryKey: CURRENT_CITIZEN_QUERY_KEY });
  }

  async function handleStale(err: ApiError) {
    const fresh = await profile.refetch();
    if (fresh.isSuccess) {
      setFormVersion((v) => v + 1);
      toast.error(err.message, { description: staleDescription(err) });
      return;
    }
    // Tải lại hỏng thì giữ form đang nhập: dựng lại từ dữ liệu cũ chỉ gặp lại 409 với updated_at cũ.
    toast.error(err.message, {
      description: "Chưa tải lại được dữ liệu mới nhất; nội dung đang nhập được giữ nguyên, vui lòng lưu lại sau.",
    });
  }

  const data = profile.data;
  if (profile.isLoading) return <Skeleton className="h-64 w-full" />;
  if (!data) {
    return (
      <LoadError
        message={profile.error?.message ?? "Không tải được hồ sơ cá nhân."}
        onRetry={() => void profile.refetch()}
      />
    );
  }

  return (
    <div className="mx-auto flex w-full max-w-3xl flex-col gap-6">
      <Card>
        <CardHeader>
          <CardTitle>Thông tin cá nhân</CardTitle>
          <CardDescription>Số CCCD không thể thay đổi: {data.citizen_id_number}</CardDescription>
          <CardAction className="flex gap-2">
            <Link href={CITIZEN_PASSWORD} className={buttonVariants({ variant: "outline", size: "sm" })}>
              <KeyRound />
              Đổi mật khẩu
            </Link>
            {!editing && (
              <Button size="sm" onClick={() => setEditing(true)}>
                <Pencil />
                Sửa
              </Button>
            )}
          </CardAction>
        </CardHeader>
        <CardContent>
          {editing ? (
            <ProfileForm
              key={formVersion}
              profile={data}
              onSaved={handleSaved}
              onCancel={() => setEditing(false)}
              onStale={handleStale}
            />
          ) : (
            <InfoList
              items={[
                ["Số CCCD", data.citizen_id_number],
                ["Họ và tên", data.full_name],
                ["Ngày sinh", data.date_of_birth ? formatDate(data.date_of_birth) : ""],
                ["Giới tính", genderLabel(data.gender)],
                ["Số điện thoại", data.phone],
                ["Email", data.email],
                ["Địa chỉ thường trú", data.permanent_address],
                ["Nơi ở hiện tại", data.address],
                ["Cập nhật lần cuối", formatDateTimeMinute(data.updated_at)],
              ]}
            />
          )}
        </CardContent>
      </Card>
      <RecentApplications profile={data} />
    </div>
  );
}
