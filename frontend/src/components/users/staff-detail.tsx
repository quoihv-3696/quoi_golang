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
import { InfoList } from "@/components/users/info-list";
import { StaffForm } from "@/components/users/staff-form";
import { UserBreadcrumb } from "@/components/users/user-breadcrumb";
import { STAFF_HOME } from "@/components/users/user-paths";
import { useCurrentAdmin } from "@/hooks/use-current-admin";
import { UNLOCK_DESCRIPTION } from "@/lib/account-status";
import { ADMIN_CHANGE_PASSWORD } from "@/lib/admin-paths";
import { formatDateTime } from "@/lib/activity-logs";
import {
  deleteAdminStaff,
  fetchAdminStaff,
  resetStaffPassword,
  setStaffLocked,
  STAFF_ADMIN_QUERY_KEY,
} from "@/lib/staff-admin";

// Chi tiết cán bộ: thông tin + phòng ban / số hồ sơ đang giữ, khóa / mở khóa, cấp lại mật khẩu, xóa và form sửa.
// Với chính admin đang đăng nhập, khóa / cấp lại mật khẩu / xóa / đổi vai trò bị ẩn (API cũng chặn bằng 422).
export function StaffDetail({ id }: { id: number }) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const { data: admin } = useCurrentAdmin();
  const staff = useQuery({
    queryKey: [...STAFF_ADMIN_QUERY_KEY, id],
    queryFn: () => fetchAdminStaff(id),
    enabled: Number.isInteger(id) && id > 0,
    retry: false,
  });
  const data = staff.data;
  // Tăng khi cần dựng lại form từ dữ liệu mới (sau khi lưu / 409); khóa, mở khóa, cấp lại mật khẩu giữ nguyên chỗ đang
  // sửa (form ghim updated_at lúc dựng).
  const [formVersion, setFormVersion] = useState(0);

  // Chờ biết admin hiện tại để không thoáng hiện nút khóa / xóa trên chính tài khoản của mình.
  if (staff.isLoading || !admin) return <Skeleton className="h-40 w-full" />;
  if (!data?.id) {
    return (
      <div className="flex flex-col gap-3">
        <UserBreadcrumb kind="staff" current="…" />
        <p className="text-muted-foreground">{staff.error?.message ?? "Không tìm thấy cán bộ."}</p>
        <Link href={STAFF_HOME} className={buttonVariants({ variant: "outline", size: "sm", className: "self-start" })}>
          Về danh sách cán bộ
        </Link>
      </div>
    );
  }

  const name = data.full_name ?? "";
  const locked = data.status === "locked";
  const isSelf = admin.id === data.id;
  const refresh = () => queryClient.invalidateQueries({ queryKey: STAFF_ADMIN_QUERY_KEY });

  return (
    <div className="flex flex-col gap-6">
      <UserBreadcrumb kind="staff" current={name} />
      <div className="flex flex-wrap items-start justify-between gap-3">
        <h2 className="flex items-center gap-2 text-xl font-semibold">
          {name} <AccountStatusBadge status={data.status} />
        </h2>
        <AccountActions
          name={name}
          login={{ label: "Email", value: data.email ?? "" }}
          locked={locked}
          isSelf={isSelf}
          deleteDescription="Chỉ xóa được khi cán bộ không còn giữ hồ sơ chưa trả kết quả và không phải super admin cuối cùng. Không thể hoàn tác."
          onToggleLock={async () => {
            await setStaffLocked(id, !locked);
            toast.success(locked ? "Đã mở khóa tài khoản." : "Đã khóa tài khoản.", {
              description: locked ? UNLOCK_DESCRIPTION : undefined,
            });
            await refresh();
          }}
          onResetPassword={async (password) => {
            await resetStaffPassword(id, password);
            await refresh();
          }}
          onDelete={async () => {
            await deleteAdminStaff(id);
            toast.success("Đã xóa tài khoản cán bộ.");
            // Bỏ cache của cán bộ vừa xóa trước khi rời trang (không refetch ra 404), rồi làm mới danh sách.
            queryClient.removeQueries({ queryKey: [...STAFF_ADMIN_QUERY_KEY, id] });
            router.push(STAFF_HOME);
            await refresh();
          }}
        />
      </div>
      {isSelf && (
        <p className="text-muted-foreground text-sm">
          Đây là tài khoản của bạn nên không thể tự khóa, cấp lại mật khẩu hoặc xóa. Đổi mật khẩu ở trang{" "}
          <Link href={ADMIN_CHANGE_PASSWORD} className="text-foreground underline underline-offset-4">
            Đổi mật khẩu
          </Link>
          .
        </p>
      )}
      <InfoList
        items={[
          ["Email", data.email],
          ["Phòng ban", data.department?.name],
          ["Trưởng phòng", data.is_leader ? "Có" : "Không"],
          ["Hồ sơ đang giữ", data.open_applications ?? 0],
          ["Đăng nhập gần nhất", formatDateTime(data.last_login_at ?? undefined)],
          ["Phải đổi mật khẩu", data.must_change_password ? "Có" : "Không"],
        ]}
      />
      <StaffForm key={formVersion} staff={data} isSelf={isSelf} onRebuild={() => setFormVersion((v) => v + 1)} />
    </div>
  );
}
