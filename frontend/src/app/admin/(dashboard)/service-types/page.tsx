"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";

import { DataTable, type DataTableColumn } from "@/components/data-table/data-table";
import { DataTableSearch } from "@/components/data-table/data-table-search";
import { ServiceCategoriesDialog } from "@/components/service-types/service-categories-dialog";
import { ServiceTypeFilters } from "@/components/service-types/service-type-filters";
import { Badge } from "@/components/ui/badge";
import { buttonVariants } from "@/components/ui/button";
import { useCurrentAdmin } from "@/hooks/use-current-admin";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import { ADMIN_HOME } from "@/lib/admin-paths";
import { formatFee, fetchServiceTypes, SERVICE_TYPES_QUERY_KEY, type ServiceTypeSummary } from "@/lib/service-types";

const BASE = `${ADMIN_HOME}/service-types`;

const columns: DataTableColumn<ServiceTypeSummary>[] = [
  { id: "code", header: "Mã", cell: (s) => s.code, className: "font-medium" },
  // Tên là link để bàn phím / trình đọc màn hình vào được trang chi tiết (click cả dòng chỉ là tiện cho chuột).
  {
    id: "name",
    header: "Tên dịch vụ",
    cell: (s) => (
      <Link href={`${BASE}/${s.id}`} className="hover:underline" onClick={(e) => e.stopPropagation()}>
        {s.name}
      </Link>
    ),
  },
  { id: "category", header: "Nhóm", cell: (s) => s.category?.name },
  { id: "department", header: "Phòng ban", cell: (s) => s.department?.name },
  { id: "days", header: "Thời hạn (ngày)", cell: (s) => s.processing_time_days, className: "text-right" },
  { id: "fee", header: "Lệ phí", cell: (s) => formatFee(s.fee), className: "text-right" },
  {
    id: "status",
    header: "Trạng thái",
    cell: (s) => (s.is_active ? <Badge>Đang nhận</Badge> : <Badge variant="secondary">Đã tắt</Badge>),
  },
  { id: "assignees", header: "Cán bộ phụ trách", cell: (s) => s.assignee_count ?? 0, className: "text-right" },
];

// Danh sách dịch vụ: super admin thấy tất cả, thêm dịch vụ và quản lý nhóm; manager chỉ thấy dịch vụ phòng mình.
export default function ServiceTypesPage() {
  const router = useRouter();
  const { data: admin } = useCurrentAdmin();
  const isSuperAdmin = admin?.role === "super_admin";
  const { params } = useTableSearchParams();
  const services = useQuery({
    queryKey: [...SERVICE_TYPES_QUERY_KEY, "list", params],
    queryFn: () => fetchServiceTypes(params),
    placeholderData: keepPreviousData,
  });

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-1 flex-wrap items-center gap-2">
          <DataTableSearch placeholder="Tìm theo mã hoặc tên…" />
          <ServiceTypeFilters showDepartment={isSuperAdmin} />
        </div>
        {isSuperAdmin && (
          <div className="flex gap-2">
            <ServiceCategoriesDialog />
            <Link href={`${BASE}/new`} className={buttonVariants()}>
              <Plus />
              Thêm dịch vụ
            </Link>
          </div>
        )}
      </div>
      {services.error && <p className="text-destructive text-sm">{services.error.message}</p>}
      <DataTable
        columns={columns}
        rows={services.data?.rows}
        rowKey={(s) => s.id ?? 0}
        meta={services.data?.meta}
        isLoading={services.isLoading}
        onRowClick={(s) => router.push(`${BASE}/${s.id}`)}
        emptyMessage={admin?.role === "manager" ? "Phòng ban của bạn chưa có dịch vụ nào." : "Không có dịch vụ nào."}
      />
    </div>
  );
}
