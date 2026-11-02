"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";

import { DataTable } from "@/components/data-table/data-table";
import { DataTableFilterSelect } from "@/components/data-table/data-table-filter-select";
import { DataTableSearch } from "@/components/data-table/data-table-search";
import { buttonVariants } from "@/components/ui/button";
import { citizenColumns } from "@/components/users/citizen-columns";
import { citizenPath, NEW_CITIZEN_PATH } from "@/components/users/user-paths";
import { UsersTabs } from "@/components/users/users-tabs";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import { ACCOUNT_STATUS_LABELS } from "@/lib/account-status";
import { CITIZEN_ADMIN_QUERY_KEY, fetchAdminCitizens } from "@/lib/citizen-admin";

const STATUS_OPTIONS = Object.entries(ACCOUNT_STATUS_LABELS).map(([value, label]) => ({ value, label }));

const FILTER_PARAMS = ["q", "status"];

// Danh sách công dân: tìm theo họ tên / CCCD / email / SĐT, lọc trạng thái; trạng thái bảng nằm trên URL.
export function CitizenTable() {
  const router = useRouter();
  const { params, get } = useTableSearchParams();
  // Đang tìm / lọc mà rỗng thì báo theo bộ lọc, không báo "chưa có công dân".
  const filtered = FILTER_PARAMS.some((key) => Boolean(get(key)));
  const citizens = useQuery({
    queryKey: [...CITIZEN_ADMIN_QUERY_KEY, "list", params],
    queryFn: () => fetchAdminCitizens(params),
    placeholderData: keepPreviousData,
  });

  return (
    <div className="flex flex-col gap-4">
      <UsersTabs />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-1 flex-wrap items-center gap-2">
          <DataTableSearch placeholder="Tìm theo tên, CCCD, email, SĐT…" />
          <DataTableFilterSelect
            param="status"
            label="Lọc theo trạng thái"
            allLabel="Mọi trạng thái"
            options={STATUS_OPTIONS}
            ignoreUnknown
          />
        </div>
        <Link href={NEW_CITIZEN_PATH} className={buttonVariants()}>
          <Plus />
          Thêm công dân
        </Link>
      </div>
      {citizens.error && <p className="text-destructive text-sm">{citizens.error.message}</p>}
      <DataTable
        columns={citizenColumns}
        rows={citizens.data?.rows}
        rowKey={(c) => c.id ?? 0}
        meta={citizens.data?.meta}
        isLoading={citizens.isLoading}
        onRowClick={(c) => router.push(citizenPath(c.id ?? 0))}
        emptyMessage={filtered ? "Không có công dân phù hợp với bộ lọc." : "Chưa có tài khoản công dân nào."}
      />
    </div>
  );
}
