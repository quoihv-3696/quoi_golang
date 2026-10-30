import Link from "next/link";

import type { DataTableColumn } from "@/components/data-table/data-table";
import { AccountStatusBadge } from "@/components/users/account-status-badge";
import { staffPath } from "@/components/users/user-paths";
import { Badge } from "@/components/ui/badge";
import { STAFF_ROLE_LABELS, isStaffRole } from "@/lib/admin-roles";
import { formatDateTime } from "@/lib/activity-logs";
import type { AdminStaff } from "@/lib/staff-admin";

export const staffColumns: DataTableColumn<AdminStaff>[] = [
  // Tên là link để bàn phím / trình đọc màn hình vào được trang chi tiết (click cả dòng chỉ là tiện cho chuột).
  {
    id: "name",
    header: "Họ tên",
    cell: (s) => (
      <Link href={staffPath(s.id ?? 0)} className="font-medium hover:underline" onClick={(e) => e.stopPropagation()}>
        {s.full_name}
      </Link>
    ),
  },
  { id: "email", header: "Email", cell: (s) => s.email },
  { id: "role", header: "Vai trò", cell: (s) => (isStaffRole(s.role) ? STAFF_ROLE_LABELS[s.role] : s.role) },
  {
    id: "department",
    header: "Phòng ban",
    cell: (s) => (
      <span className="flex items-center gap-2">
        {s.department?.name ?? <span className="text-muted-foreground">—</span>}
        {s.is_leader && <Badge variant="secondary">Trưởng phòng</Badge>}
      </span>
    ),
  },
  { id: "status", header: "Trạng thái", cell: (s) => <AccountStatusBadge status={s.status} /> },
  { id: "last-login", header: "Đăng nhập gần nhất", cell: (s) => formatDateTime(s.last_login_at ?? undefined) },
];
