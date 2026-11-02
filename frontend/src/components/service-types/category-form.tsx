"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { toast } from "sonner";
import { z } from "zod";

import { FormInputField } from "@/components/form-fields";
import { FormTextareaField } from "@/components/service-types/form-controls";
import { Button } from "@/components/ui/button";
import { FieldGroup } from "@/components/ui/field";
import { ApiError, isStaleUpdate } from "@/lib/api-client";
import {
  createServiceCategory,
  type ServiceCategory,
  type ServiceCategoryInput,
  updateServiceCategory,
} from "@/lib/service-categories";

// Khớp validate nhóm ở backend (mã như phòng ban, tên ≤ 255, mô tả ≤ 1000, thứ tự 0–9999).
const schema = z.object({
  code: z
    .string()
    .trim()
    .regex(/^[A-Za-z0-9_-]{1,50}$/, "Mã tối đa 50 ký tự, chỉ gồm chữ không dấu, số, - và _"),
  name: z.string().trim().min(1, "Vui lòng nhập tên nhóm").max(255, "Tên tối đa 255 ký tự"),
  description: z.string().trim().max(1000, "Mô tả tối đa 1000 ký tự"),
  sort_order: z
    .string()
    .trim()
    .refine((v) => /^\d+$/.test(v) && Number(v) <= 9999, "Thứ tự phải từ 0 đến 9999"),
});
type Values = z.infer<typeof schema>;
const FIELDS = ["code", "name", "description", "sort_order"] as const;

type CategoryFormProps = {
  // Có category = sửa (gửi kèm updated_at đã đọc); không có = tạo mới.
  category?: ServiceCategory;
  // Gọi sau khi lưu xong, hoặc khi gặp lỗi không gắn được vào ô nào (vd. 409 bị sửa ở nơi khác) để tải lại dữ liệu.
  onDone: (saved: boolean) => void;
  onCancel: () => void;
};

export function CategoryForm({ category, onDone, onCancel }: CategoryFormProps) {
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: {
      code: category?.code ?? "",
      name: category?.name ?? "",
      description: category?.description ?? "",
      sort_order: String(category?.sort_order ?? 0),
    },
  });

  async function submit(values: Values) {
    const input: ServiceCategoryInput = {
      code: values.code,
      name: values.name,
      description: values.description || null,
      sort_order: Number(values.sort_order),
    };
    try {
      if (category?.id) await updateServiceCategory(category.id, { ...input, updated_at: category.updated_at ?? "" });
      else await createServiceCategory(input);
      toast.success(category ? "Đã lưu nhóm dịch vụ." : "Đã tạo nhóm dịch vụ.");
      onDone(true);
    } catch (err) {
      const fields = err instanceof ApiError ? err.fields : {};
      const known = FIELDS.filter((name) => fields[name]);
      for (const name of known) form.setError(name, { message: fields[name] });
      if (known.length === 0) {
        const stale = isStaleUpdate(err);
        toast.error(err instanceof Error ? err.message : "Chưa lưu được nhóm dịch vụ.", {
          description: stale
            ? "Đã tải lại dữ liệu mới nhất; các thay đổi chưa lưu của bạn bị bỏ, vui lòng sửa lại."
            : undefined,
        });
        // Chỉ tải lại khi bản ghi bị sửa ở nơi khác; lỗi khác giữ nguyên form để người dùng sửa tiếp.
        if (stale) onDone(false);
      }
    }
  }

  return (
    <form onSubmit={form.handleSubmit(submit)} noValidate className="grid gap-3 rounded-lg border p-3">
      <FieldGroup>
        <FormInputField control={form.control} name="code" label="Mã nhóm" autoComplete="off" />
        <FormInputField control={form.control} name="name" label="Tên nhóm" autoComplete="off" />
        <FormInputField control={form.control} name="sort_order" label="Thứ tự hiển thị" type="number" />
        <FormTextareaField control={form.control} name="description" label="Mô tả" />
      </FieldGroup>
      <div className="flex gap-2">
        <Button type="submit" size="sm" disabled={form.formState.isSubmitting}>
          {form.formState.isSubmitting ? "Đang lưu…" : "Lưu"}
        </Button>
        <Button type="button" size="sm" variant="ghost" onClick={onCancel}>
          Hủy
        </Button>
      </div>
    </form>
  );
}
