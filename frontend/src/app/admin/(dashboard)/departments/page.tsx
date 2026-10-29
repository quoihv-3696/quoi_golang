"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";

import { DataTable, type DataTableColumn } from "@/components/data-table/data-table";
import { DataTableSearch } from "@/components/data-table/data-table-search";
import { DepartmentFormDialog } from "@/components/departments/department-form-dialog";
import { Button } from "@/components/ui/button";
import { useCurrentAdmin } from "@/hooks/use-current-admin";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import { ADMIN_HOME } from "@/lib/admin-paths";
import { type Department, DEPARTMENTS_QUERY_KEY, fetchDepartments } from "@/lib/departments";

const columns: DataTableColumn<Department>[] = [
  { id: "code", header: "Mã", cell: (d) => d.code, className: "font-medium" },
  // Tên là link để bàn phím / trình đọc màn hình vào được trang chi tiết (click cả dòng chỉ là tiện cho chuột).
  {
    id: "name",
    header: "Tên phòng ban",
    cell: (d) => (
      <Link href={`${ADMIN_HOME}/departments/${d.id}`} className="hover:underline" onClick={(e) => e.stopPropagation()}>
        {d.name}
      </Link>
    ),
  },
  {
    id: "leader",
    header: "Trưởng phòng",
    cell: (d) => d.leader?.full_name ?? <span className="text-muted-foreground">Chưa có</span>,
  },
  { id: "staff", header: "Số cán bộ", cell: (d) => d.staff_count ?? 0, className: "text-right" },
  { id: "address", header: "Địa chỉ", cell: (d) => d.address ?? "", className: "text-muted-foreground" },
];

// Danh sách phòng ban: super admin thấy tất cả và tạo mới; manager chỉ thấy phòng mình.
export default function DepartmentsPage() {
  const router = useRouter();
  const { data: admin } = useCurrentAdmin();
  const { params } = useTableSearchParams();
  const departments = useQuery({
    queryKey: [...DEPARTMENTS_QUERY_KEY, "list", params],
    queryFn: () => fetchDepartments(params),
    placeholderData: keepPreviousData,
  });
  const open = (d: Department) => router.push(`${ADMIN_HOME}/departments/${d.id}`);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <DataTableSearch placeholder="Tìm theo mã hoặc tên…" />
        {admin?.role === "super_admin" && (
          <DepartmentFormDialog
            onSaved={open}
            trigger={
              <Button>
                <Plus />
                Thêm phòng ban
              </Button>
            }
          />
        )}
      </div>
      {departments.error && <p className="text-destructive text-sm">{departments.error.message}</p>}
      <DataTable
        columns={columns}
        rows={departments.data?.rows}
        rowKey={(d) => d.id ?? 0}
        meta={departments.data?.meta}
        isLoading={departments.isLoading}
        onRowClick={open}
        emptyMessage={admin?.role === "manager" ? "Bạn chưa thuộc phòng ban nào." : "Chưa có phòng ban nào."}
      />
    </div>
  );
}
