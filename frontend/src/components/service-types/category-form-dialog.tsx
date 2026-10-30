"use client";

import { CategoryForm } from "@/components/service-types/category-form";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import type { ServiceCategory } from "@/lib/service-categories";

type CategoryFormDialogProps = {
  // Có category = sửa; không có = tạo mới.
  category?: ServiceCategory;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  // Gọi khi form xong (đã lưu, hoặc lỗi không gắn được vào ô nào) để trang tải lại dữ liệu; chỉ đóng dialog khi đã lưu.
  onDone: () => void | Promise<void>;
};

// Dialog tạo / sửa nhóm dịch vụ, dùng chung cho bảng nhóm và trang một nhóm.
export function CategoryFormDialog({ category, open, onOpenChange, onDone }: CategoryFormDialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{category ? "Sửa nhóm dịch vụ" : "Thêm nhóm dịch vụ"}</DialogTitle>
          <DialogDescription>Nhóm chỉ xóa được khi không còn dịch vụ nào thuộc nhóm.</DialogDescription>
        </DialogHeader>
        {/* key = updated_at: sau 409 "sửa ở nơi khác" dữ liệu tải lại thì form dựng lại từ bản mới nhất. */}
        <CategoryForm
          key={category?.updated_at ?? "new"}
          category={category}
          onCancel={() => onOpenChange(false)}
          onDone={async (saved) => {
            if (saved) onOpenChange(false);
            await onDone();
          }}
        />
      </DialogContent>
    </Dialog>
  );
}
