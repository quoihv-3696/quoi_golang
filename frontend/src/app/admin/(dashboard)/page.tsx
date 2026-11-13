"use client";

import { ApplicationStatusStatCards } from "@/components/dashboard/application-status-stat-cards";
import { RoleShortcutCards } from "@/components/dashboard/role-shortcut-cards";
import { useCurrentAdmin } from "@/hooks/use-current-admin";
import { STAFF_ROLE_LABELS } from "@/lib/admin-roles";

// Trang chủ: số liệu hồ sơ theo trạng thái trong phạm vi quyền + lối tắt tới chức năng của vai trò.
// Tên trang (h1) do DashboardShell render nên lời chào chỉ là đoạn văn.
export default function DashboardHomePage() {
  const { data: admin } = useCurrentAdmin();
  if (!admin) return null;

  return (
    <div className="flex flex-col gap-6">
      <p className="text-muted-foreground">
        Xin chào <span className="text-foreground font-medium">{admin.full_name}</span> ·{" "}
        {STAFF_ROLE_LABELS[admin.role]}
        {admin.department && ` · ${admin.department.name}`}
      </p>
      <ApplicationStatusStatCards role={admin.role} />
      <RoleShortcutCards role={admin.role} />
    </div>
  );
}
