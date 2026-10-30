import Link from "next/link";

import type { DataTableColumn } from "@/components/data-table/data-table";
import { AccountStatusBadge } from "@/components/users/account-status-badge";
import { citizenPath } from "@/components/users/user-paths";
import { formatDateTime } from "@/lib/activity-logs";
import type { AdminCitizen } from "@/lib/citizen-admin";

export const citizenColumns: DataTableColumn<AdminCitizen>[] = [
  { id: "cccd", header: "Số CCCD", cell: (c) => c.citizen_id_number, className: "font-medium" },
  // Tên là link để bàn phím / trình đọc màn hình vào được trang chi tiết (click cả dòng chỉ là tiện cho chuột).
  {
    id: "name",
    header: "Họ tên",
    cell: (c) => (
      <Link href={citizenPath(c.id ?? 0)} className="hover:underline" onClick={(e) => e.stopPropagation()}>
        {c.full_name}
      </Link>
    ),
  },
  { id: "email", header: "Email", cell: (c) => c.email },
  { id: "phone", header: "Số điện thoại", cell: (c) => c.phone },
  { id: "status", header: "Trạng thái", cell: (c) => <AccountStatusBadge status={c.status} /> },
  { id: "last-login", header: "Đăng nhập gần nhất", cell: (c) => formatDateTime(c.last_login_at) },
];
