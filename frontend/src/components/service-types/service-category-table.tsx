"use client";

import { useQuery } from "@tanstack/react-query";
import { Pencil, Plus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { DataTable, type DataTableColumn } from "@/components/data-table/data-table";
import { CategoryDeleteButton } from "@/components/service-types/category-delete-button";
import { CategoryFormDialog } from "@/components/service-types/category-form-dialog";
import { categoryPath } from "@/components/service-types/service-type-paths";
import { useRefreshCategories } from "@/components/service-types/use-refresh-categories";
import { Button } from "@/components/ui/button";
import { fetchServiceCategories, type ServiceCategory, SERVICE_CATEGORIES_QUERY_KEY } from "@/lib/service-categories";

// Đang tạo mới ("new"), đang sửa một nhóm, hoặc không mở form.
// Đang sửa nhóm nào (theo id, lấy bản mới nhất từ danh sách) hoặc đang tạo mới.
type Editing = number | "new";

// Bảng nhóm dịch vụ của super admin: bấm một nhóm để vào trang dịch vụ của nhóm; sửa / xóa ngay trên dòng.
export function ServiceCategoryTable() {
  const router = useRouter();
  const refresh = useRefreshCategories();
  const [editing, setEditing] = useState<Editing>();
  const categories = useQuery({ queryKey: SERVICE_CATEGORIES_QUERY_KEY, queryFn: fetchServiceCategories });
  // Lấy nhóm đang sửa từ dữ liệu mới nhất: sau 409 "sửa ở nơi khác" danh sách tải lại thì dialog nhận updated_at mới.
  const editingCategory = typeof editing === "number" ? categories.data?.find((c) => c.id === editing) : undefined;

  const columns: DataTableColumn<ServiceCategory>[] = [
    { id: "sort", header: "Thứ tự", cell: (c) => c.sort_order, className: "w-20 text-right" },
    { id: "code", header: "Mã", cell: (c) => c.code, className: "font-medium" },
    // Tên là link để bàn phím / trình đọc màn hình vào được nhóm (click cả dòng chỉ là tiện cho chuột).
    {
      id: "name",
      header: "Tên nhóm",
      cell: (c) => (
        <Link href={categoryPath(c.id ?? 0)} className="hover:underline" onClick={(e) => e.stopPropagation()}>
          {c.name}
        </Link>
      ),
    },
    { id: "description", header: "Mô tả", cell: (c) => <span className="line-clamp-2">{c.description}</span> },
    { id: "count", header: "Số dịch vụ", cell: (c) => c.service_count ?? 0, className: "text-right" },
    {
      id: "actions",
      header: <span className="sr-only">Thao tác</span>,
      className: "w-24",
      // Sự kiện từ dialog (portal) vẫn nổi bọt lên dòng theo cây React nên chặn ở đây để không mở trang nhóm.
      cell: (c) => (
        <div className="flex justify-end gap-1" onClick={(e) => e.stopPropagation()}>
          <Button size="icon-sm" variant="ghost" aria-label={`Sửa ${c.name}`} onClick={() => setEditing(c.id ?? 0)}>
            <Pencil />
          </Button>
          <CategoryDeleteButton category={c} onDeleted={refresh} compact />
        </div>
      ),
    },
  ];

  return (
    <div className="flex flex-col gap-4">
      <div className="flex justify-end">
        <Button onClick={() => setEditing("new")}>
          <Plus />
          Thêm nhóm
        </Button>
      </div>
      {categories.error && <p className="text-destructive text-sm">{categories.error.message}</p>}
      <DataTable
        columns={columns}
        rows={categories.data}
        rowKey={(c) => c.id ?? 0}
        isLoading={categories.isLoading}
        onRowClick={(c) => router.push(categoryPath(c.id ?? 0))}
        emptyMessage="Chưa có nhóm dịch vụ nào."
      />
      <CategoryFormDialog
        // key dựng lại form theo nhóm đang sửa (defaultValues chỉ đọc lúc mount).
        key={editing === "new" || !editing ? "new" : editing}
        category={editingCategory}
        // Nhóm đang sửa vừa bị xóa ở nơi khác (không còn trong danh sách) thì đóng, không biến thành form tạo mới.
        open={editing === "new" || editingCategory !== undefined}
        onOpenChange={(open) => !open && setEditing(undefined)}
        onDone={refresh}
      />
    </div>
  );
}
