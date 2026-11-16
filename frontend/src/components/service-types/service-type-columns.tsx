import Link from "next/link";

import type { DataTableColumn } from "@/components/data-table/data-table";
import { servicePath } from "@/components/service-types/service-type-paths";
import { Badge } from "@/components/ui/badge";
import { formatFee, type ServiceTypeSummary } from "@/lib/service-types";

// Cột bảng dịch vụ; trang của một nhóm ẩn cột "Nhóm" vì cả bảng cùng nhóm.
export function serviceTypeColumns(showCategory: boolean): DataTableColumn<ServiceTypeSummary>[] {
  return [
    { id: "code", header: "Mã", cell: (s) => s.code, className: "font-medium" },
    // Tên là link để bàn phím / trình đọc màn hình vào được trang chi tiết (click cả dòng chỉ là tiện cho chuột).
    {
      id: "name",
      header: "Tên dịch vụ",
      cell: (s) => (
        <Link
          href={servicePath(s.category?.id ?? 0, s.id ?? 0)}
          className="hover:underline"
          onClick={(e) => e.stopPropagation()}
        >
          {s.name}
        </Link>
      ),
    },
    ...(showCategory ? [{ id: "category", header: "Nhóm", cell: (s: ServiceTypeSummary) => s.category?.name }] : []),
    { id: "department", header: "Phòng ban", cell: (s) => s.department?.name },
    { id: "days", header: "Thời hạn (ngày)", cell: (s) => s.processing_time_days, className: "text-right" },
    { id: "fee", header: "Lệ phí", cell: (s) => formatFee(s.fee), className: "text-right" },
    {
      id: "status",
      header: "Trạng thái",
      cell: (s) =>
        s.is_active ? <Badge variant="outline">Đang nhận</Badge> : <Badge variant="secondary">Đã tắt</Badge>,
    },
    { id: "assignees", header: "Cán bộ phụ trách", cell: (s) => s.assignee_count ?? 0, className: "text-right" },
  ];
}
