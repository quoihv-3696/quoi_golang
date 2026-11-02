"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";

import { DataTable } from "@/components/data-table/data-table";
import { DataTableFilterSelect } from "@/components/data-table/data-table-filter-select";
import { DataTableSearch } from "@/components/data-table/data-table-search";
import { buttonVariants } from "@/components/ui/button";
import { staffColumns } from "@/components/users/staff-columns";
import { NEW_STAFF_PATH, staffPath } from "@/components/users/user-paths";
import { UsersTabs } from "@/components/users/users-tabs";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import { ACCOUNT_STATUS_LABELS } from "@/lib/account-status";
import { STAFF_ROLE_LABELS, STAFF_ROLES } from "@/lib/admin-roles";
import { DEPARTMENTS_QUERY_KEY, fetchAllDepartments } from "@/lib/departments";
import { fetchAdminStaffList, STAFF_ADMIN_QUERY_KEY } from "@/lib/staff-admin";

const ROLE_OPTIONS = STAFF_ROLES.map((value) => ({ value, label: STAFF_ROLE_LABELS[value] }));
const STATUS_OPTIONS = Object.entries(ACCOUNT_STATUS_LABELS).map(([value, label]) => ({ value, label }));

const FILTER_PARAMS = ["q", "role", "status", "department_id"];

// Danh sách cán bộ: tìm theo họ tên / email, lọc vai trò, trạng thái, phòng ban; trạng thái bảng nằm trên URL.
export function StaffTable() {
  const router = useRouter();
  const { params, get } = useTableSearchParams();
  // Đang tìm / lọc mà rỗng thì báo theo bộ lọc, không báo "chưa có cán bộ".
  const filtered = FILTER_PARAMS.some((key) => Boolean(get(key)));
  const staff = useQuery({
    queryKey: [...STAFF_ADMIN_QUERY_KEY, "list", params],
    queryFn: () => fetchAdminStaffList(params),
    placeholderData: keepPreviousData,
  });
  const departments = useQuery({
    queryKey: [...DEPARTMENTS_QUERY_KEY, "all"],
    queryFn: fetchAllDepartments,
  });

  return (
    <div className="flex flex-col gap-4">
      <UsersTabs />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-1 flex-wrap items-center gap-2">
          <DataTableSearch placeholder="Tìm theo tên hoặc email…" />
          <DataTableFilterSelect
            param="role"
            label="Lọc theo vai trò"
            allLabel="Mọi vai trò"
            options={ROLE_OPTIONS}
            ignoreUnknown
          />
          <DataTableFilterSelect
            param="status"
            label="Lọc theo trạng thái"
            allLabel="Mọi trạng thái"
            options={STATUS_OPTIONS}
            ignoreUnknown
          />
          <DataTableFilterSelect
            param="department_id"
            label="Lọc theo phòng ban"
            allLabel="Mọi phòng ban"
            options={(departments.data ?? []).map((d) => ({ value: String(d.id), label: d.name ?? "" }))}
          />
        </div>
        <Link href={NEW_STAFF_PATH} className={buttonVariants()}>
          <Plus />
          Thêm cán bộ
        </Link>
      </div>
      {staff.error && <p className="text-destructive text-sm">{staff.error.message}</p>}
      <DataTable
        columns={staffColumns}
        rows={staff.data?.rows}
        rowKey={(s) => s.id ?? 0}
        meta={staff.data?.meta}
        isLoading={staff.isLoading}
        onRowClick={(s) => router.push(staffPath(s.id ?? 0))}
        emptyMessage={filtered ? "Không có cán bộ phù hợp với bộ lọc." : "Chưa có tài khoản cán bộ nào."}
      />
    </div>
  );
}
