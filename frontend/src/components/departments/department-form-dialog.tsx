"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";
import { z } from "zod";

import { FormInputField } from "@/components/form-fields";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { FieldGroup } from "@/components/ui/field";
import { ApiError, isStaleUpdate } from "@/lib/api-client";
import { createDepartment, type Department, DEPARTMENTS_QUERY_KEY, updateDepartment } from "@/lib/departments";

// Khớp validateDepartment ở backend; backend vẫn kiểm lại (và báo trùng mã 409 ở ô code).
const departmentSchema = z.object({
  code: z
    .string()
    .trim()
    .regex(/^[A-Za-z0-9_-]{1,50}$/, "Mã tối đa 50 ký tự, chỉ gồm chữ không dấu, số, - và _"),
  name: z.string().trim().min(1, "Vui lòng nhập tên phòng ban").max(255, "Tên tối đa 255 ký tự"),
  address: z.string().trim().max(500, "Địa chỉ tối đa 500 ký tự"),
});

type DepartmentValues = z.infer<typeof departmentSchema>;
const FIELDS = ["code", "name", "address"] as const;

type DepartmentFormDialogProps = {
  trigger: React.ReactElement;
  // Có department = sửa (giữ nguyên trưởng phòng hiện tại, gửi kèm updated_at đã đọc); không có = tạo mới.
  department?: Department;
  // Gọi sau khi dialog đóng hẳn (hết hiệu ứng): chuyển trang ngay lúc đang đóng thì Next giữ trang cũ ở dạng ẩn kèm form
  // dở dang (trùng id ô nhập với trang mới).
  onSaved: (department: Department) => void;
};

export function DepartmentFormDialog({ trigger, department, onSaved }: DepartmentFormDialogProps) {
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  // Phòng ban vừa lưu, chờ dialog đóng hẳn rồi mới báo onSaved.
  const [saved, setSaved] = useState<Department>();
  const form = useForm<DepartmentValues>({
    resolver: zodResolver(departmentSchema),
    defaultValues: { code: "", name: "", address: "" },
  });

  function handleOpenChange(next: boolean) {
    if (form.formState.isSubmitting) return;
    if (next) {
      form.reset({ code: department?.code ?? "", name: department?.name ?? "", address: department?.address ?? "" });
    }
    setOpen(next);
  }

  function handleOpenChangeComplete(isOpen: boolean) {
    if (isOpen || !saved) return;
    onSaved(saved);
    setSaved(undefined);
  }

  async function submit(values: DepartmentValues) {
    const input = { ...values, address: values.address || null, leader_id: department?.leader?.id ?? null };
    try {
      setSaved(
        department?.id
          ? await updateDepartment(department.id, { ...input, updated_at: department.updated_at ?? "" })
          : await createDepartment(input),
      );
      toast.success(department ? "Đã lưu phòng ban." : "Đã tạo phòng ban.");
      setOpen(false);
    } catch (err) {
      const fields = err instanceof ApiError ? err.fields : {};
      const known = FIELDS.filter((name) => fields[name]);
      for (const name of known) form.setError(name, { message: fields[name] });
      if (known.length === 0) {
        const stale = isStaleUpdate(err);
        toast.error(err instanceof Error ? err.message : "Chưa lưu được phòng ban.", {
          description: stale ? "Đã tải lại dữ liệu mới nhất; vui lòng mở lại để sửa." : undefined,
        });
        // Chỉ 409 stale_update ("vừa được sửa ở nơi khác") mới tải lại và đóng dialog: mở lại thì form nạp bản mới nhất,
        // không lưu tiếp bản đang gõ đè lên thay đổi của người khác. Lỗi khác giữ dialog và nội dung đã nhập.
        if (stale) {
          setOpen(false);
          await queryClient.invalidateQueries({ queryKey: DEPARTMENTS_QUERY_KEY });
        }
      }
    }
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange} onOpenChangeComplete={handleOpenChangeComplete}>
      <DialogTrigger render={trigger} />
      <DialogContent>
        <form onSubmit={form.handleSubmit(submit)} noValidate className="grid gap-4">
          <DialogHeader>
            <DialogTitle>{department ? "Sửa phòng ban" : "Thêm phòng ban"}</DialogTitle>
            <DialogDescription>Trưởng phòng và cán bộ quản lý ở trang chi tiết phòng ban.</DialogDescription>
          </DialogHeader>
          <FieldGroup>
            <FormInputField control={form.control} name="code" label="Mã phòng ban" autoComplete="off" />
            <FormInputField control={form.control} name="name" label="Tên phòng ban" autoComplete="off" />
            <FormInputField control={form.control} name="address" label="Địa chỉ" autoComplete="off" />
          </FieldGroup>
          <DialogFooter>
            <Button type="submit" disabled={form.formState.isSubmitting}>
              {form.formState.isSubmitting ? "Đang lưu…" : "Lưu"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
