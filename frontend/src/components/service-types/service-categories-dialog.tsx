"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { FolderTree, Pencil, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { CategoryForm } from "@/components/service-types/category-form";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import {
  deleteServiceCategory,
  fetchServiceCategories,
  type ServiceCategory,
  SERVICE_CATEGORIES_QUERY_KEY,
} from "@/lib/service-categories";
import { SERVICE_TYPES_QUERY_KEY } from "@/lib/service-types";

// Đang tạo mới ("new"), đang sửa một nhóm, hoặc không mở form.
type Editing = "new" | ServiceCategory | undefined;

// Dialog quản lý nhóm dịch vụ (chỉ super admin): danh sách + tạo / sửa / xóa. Xóa bị chặn (409) khi nhóm còn dịch vụ.
export function ServiceCategoriesDialog() {
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState<Editing>();
  const categories = useQuery({
    queryKey: SERVICE_CATEGORIES_QUERY_KEY,
    queryFn: fetchServiceCategories,
    enabled: open,
  });
  // Nhóm đổi thì tên / số dịch vụ trong danh sách dịch vụ cũng đổi.
  const refresh = () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: SERVICE_CATEGORIES_QUERY_KEY }),
      queryClient.invalidateQueries({ queryKey: SERVICE_TYPES_QUERY_KEY }),
    ]);

  async function remove(category: ServiceCategory) {
    await deleteServiceCategory(category.id ?? 0);
    toast.success(`Đã xóa nhóm ${category.name}.`);
    await refresh();
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (!next) setEditing(undefined);
      }}
    >
      <DialogTrigger
        render={
          <Button variant="outline">
            <FolderTree />
            Nhóm dịch vụ
          </Button>
        }
      />
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Nhóm dịch vụ</DialogTitle>
          <DialogDescription>Nhóm chỉ xóa được khi không còn dịch vụ nào thuộc nhóm.</DialogDescription>
        </DialogHeader>
        {editing ? (
          <CategoryForm
            key={editing === "new" ? "new" : editing.id}
            category={editing === "new" ? undefined : editing}
            onCancel={() => setEditing(undefined)}
            onDone={async () => {
              setEditing(undefined);
              await refresh();
            }}
          />
        ) : (
          <Button size="sm" className="self-start" onClick={() => setEditing("new")}>
            <Plus />
            Thêm nhóm
          </Button>
        )}
        {categories.error && <p className="text-destructive text-sm">{categories.error.message}</p>}
        <ul className="flex max-h-80 flex-col gap-1 overflow-y-auto" aria-busy={categories.isFetching}>
          {categories.data?.map((category) => (
            <li key={category.id} className="flex items-center justify-between gap-3 rounded-lg border p-2">
              <div className="flex min-w-0 flex-col">
                <span className="truncate font-medium">
                  {category.name} <span className="text-muted-foreground font-normal">({category.code})</span>
                </span>
                <span className="text-muted-foreground truncate text-xs">
                  Thứ tự {category.sort_order} · {category.service_count ?? 0} dịch vụ
                  {category.description ? ` · ${category.description}` : ""}
                </span>
              </div>
              <div className="flex shrink-0 gap-1">
                <Button
                  size="icon-sm"
                  variant="ghost"
                  aria-label={`Sửa ${category.name}`}
                  onClick={() => setEditing(category)}
                >
                  <Pencil />
                </Button>
                <ConfirmDialog
                  title={`Xóa nhóm ${category.name}?`}
                  description="Chỉ xóa được khi nhóm không còn dịch vụ."
                  confirmLabel="Xóa nhóm"
                  destructive
                  onConfirm={() => remove(category)}
                  trigger={
                    <Button size="icon-sm" variant="ghost" aria-label={`Xóa ${category.name}`}>
                      <Trash2 />
                    </Button>
                  }
                />
              </div>
            </li>
          ))}
          {categories.data?.length === 0 && <li className="text-muted-foreground p-2 text-sm">Chưa có nhóm nào.</li>}
        </ul>
      </DialogContent>
    </Dialog>
  );
}
