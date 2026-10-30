"use client";

import { Trash2 } from "lucide-react";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { Button } from "@/components/ui/button";
import { deleteServiceCategory, type ServiceCategory } from "@/lib/service-categories";

type CategoryDeleteButtonProps = {
  category: ServiceCategory;
  // Gọi sau khi xóa thành công (làm mới danh sách / chuyển trang).
  onDeleted: () => void | Promise<void>;
  // Nút chữ (trang một nhóm) hoặc nút biểu tượng (dòng của bảng).
  compact?: boolean;
};

// Xóa nhóm có xác nhận. Nhóm còn dịch vụ thì API trả 409, ConfirmDialog báo lỗi bằng toast và giữ dialog.
export function CategoryDeleteButton({ category, onDeleted, compact = false }: CategoryDeleteButtonProps) {
  async function remove() {
    await deleteServiceCategory(category.id ?? 0);
    toast.success(`Đã xóa nhóm ${category.name}.`);
    await onDeleted();
  }

  return (
    <ConfirmDialog
      title={`Xóa nhóm ${category.name}?`}
      description="Chỉ xóa được khi nhóm không còn dịch vụ."
      confirmLabel="Xóa nhóm"
      destructive
      onConfirm={remove}
      trigger={
        compact ? (
          <Button size="icon-sm" variant="ghost" aria-label={`Xóa ${category.name}`}>
            <Trash2 />
          </Button>
        ) : (
          <Button variant="destructive">
            <Trash2 />
            Xóa nhóm
          </Button>
        )
      }
    />
  );
}
