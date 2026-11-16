"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

import { buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { AccountActions } from "@/components/users/account-actions";
import { AccountStatusBadge } from "@/components/users/account-status-badge";
import { CitizenForm } from "@/components/users/citizen-form";
import { InfoList } from "@/components/users/info-list";
import { UserBreadcrumb } from "@/components/users/user-breadcrumb";
import { CITIZENS_HOME } from "@/components/users/user-paths";
import { UNLOCK_DESCRIPTION } from "@/lib/account-status";
import { formatDateTime } from "@/lib/activity-logs";
import {
  CITIZEN_ADMIN_QUERY_KEY,
  deleteAdminCitizen,
  fetchAdminCitizen,
  resetCitizenPassword,
  setCitizenLocked,
} from "@/lib/citizen-admin";

// Chi tiết công dân: thông tin + số hồ sơ, khóa / mở khóa, cấp lại mật khẩu, xóa và form sửa hồ sơ.
export function CitizenDetail({ id }: { id: number }) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const citizen = useQuery({
    queryKey: [...CITIZEN_ADMIN_QUERY_KEY, id],
    queryFn: () => fetchAdminCitizen(id),
    enabled: Number.isInteger(id) && id > 0,
    retry: false,
  });
  const data = citizen.data;
  // Tăng khi cần dựng lại form từ dữ liệu mới (sau khi lưu / 409); khóa, mở khóa, cấp lại mật khẩu giữ nguyên chỗ đang
  // sửa (form ghim updated_at lúc dựng).
  const [formVersion, setFormVersion] = useState(0);

  if (citizen.isLoading) return <Skeleton className="h-40 w-full" />;
  if (!data?.id) {
    return (
      <div className="flex flex-col gap-3">
        <UserBreadcrumb kind="citizen" current="…" />
        <p className="text-muted-foreground">{citizen.error?.message ?? "Không tìm thấy công dân."}</p>
        <Link
          href={CITIZENS_HOME}
          className={buttonVariants({ variant: "outline", size: "sm", className: "self-start" })}
        >
          Về danh sách công dân
        </Link>
      </div>
    );
  }

  const name = data.full_name ?? "";
  const locked = data.status === "locked";
  const refresh = () => queryClient.invalidateQueries({ queryKey: CITIZEN_ADMIN_QUERY_KEY });

  return (
    <div className="flex flex-col gap-6">
      <UserBreadcrumb kind="citizen" current={name} />
      <div className="flex flex-wrap items-start justify-between gap-3">
        <h2 className="flex items-center gap-2 text-xl font-semibold">
          {name} <AccountStatusBadge status={data.status} />
        </h2>
        <AccountActions
          name={name}
          login={{ label: "Số CCCD", value: data.citizen_id_number ?? "" }}
          locked={locked}
          deleteDescription="Chỉ xóa được khi công dân không còn hồ sơ chưa trả kết quả. Không thể hoàn tác."
          onToggleLock={async () => {
            await setCitizenLocked(id, !locked);
            toast.success(locked ? "Đã mở khóa tài khoản." : "Đã khóa tài khoản.", {
              description: locked ? UNLOCK_DESCRIPTION : undefined,
            });
            await refresh();
          }}
          onResetPassword={async (password) => {
            await resetCitizenPassword(id, password);
            await refresh();
          }}
          onDelete={async () => {
            await deleteAdminCitizen(id);
            toast.success("Đã xóa tài khoản công dân.");
            // Bỏ cache của công dân vừa xóa trước khi rời trang (không refetch ra 404), rồi làm mới danh sách.
            queryClient.removeQueries({ queryKey: [...CITIZEN_ADMIN_QUERY_KEY, id] });
            router.push(CITIZENS_HOME);
            await refresh();
          }}
        />
      </div>
      <InfoList
        items={[
          ["Số CCCD", data.citizen_id_number],
          ["Hồ sơ đã nộp", data.application_count ?? 0],
          ["Hồ sơ chưa đóng", data.open_applications ?? 0],
          ["Đăng nhập gần nhất", formatDateTime(data.last_login_at)],
          ["Ngày tạo", formatDateTime(data.created_at)],
          ["Phải đổi mật khẩu", data.must_change_password ? "Có" : "Không"],
        ]}
      />
      <CitizenForm key={formVersion} citizen={data} onRebuild={() => setFormVersion((v) => v + 1)} />
    </div>
  );
}
