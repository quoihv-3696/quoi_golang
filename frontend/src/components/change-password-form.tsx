"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { FormInputField } from "@/components/form-fields";
import { Button } from "@/components/ui/button";
import { FieldGroup } from "@/components/ui/field";

// Khớp auth.ValidatePassword ở backend: 8–72 byte (bcrypt bỏ phần sau 72 byte).
const passwordSchema = z
  .object({
    current_password: z.string().min(1, "Vui lòng nhập mật khẩu hiện tại"),
    new_password: z
      .string()
      .min(8, "Mật khẩu mới tối thiểu 8 ký tự")
      .refine((v) => new TextEncoder().encode(v).length <= 72, "Mật khẩu mới tối đa 72 byte"),
    confirm_password: z.string(),
  })
  .refine((v) => v.new_password === v.confirm_password, {
    path: ["confirm_password"],
    message: "Nhập lại mật khẩu mới không khớp",
  })
  .refine((v) => v.new_password !== v.current_password, {
    path: ["new_password"],
    message: "Mật khẩu mới phải khác mật khẩu hiện tại",
  });

export type ChangePasswordValues = z.infer<typeof passwordSchema>;

type ChangePasswordFormProps = {
  // Trả lỗi theo trường từ API (422) để gắn vào đúng ô.
  onSubmit: (values: ChangePasswordValues) => Promise<Record<string, string> | void>;
};

export function ChangePasswordForm({ onSubmit }: ChangePasswordFormProps) {
  const form = useForm<ChangePasswordValues>({
    resolver: zodResolver(passwordSchema),
    defaultValues: { current_password: "", new_password: "", confirm_password: "" },
  });

  async function submit(values: ChangePasswordValues) {
    const fields = await onSubmit(values);
    for (const [name, message] of Object.entries(fields ?? {})) {
      if (name === "current_password" || name === "new_password") form.setError(name, { message });
    }
  }

  return (
    <form onSubmit={form.handleSubmit(submit)} noValidate>
      <FieldGroup>
        <FormInputField
          control={form.control}
          name="current_password"
          label="Mật khẩu hiện tại"
          type="password"
          autoComplete="current-password"
        />
        <FormInputField
          control={form.control}
          name="new_password"
          label="Mật khẩu mới"
          type="password"
          autoComplete="new-password"
        />
        <FormInputField
          control={form.control}
          name="confirm_password"
          label="Nhập lại mật khẩu mới"
          type="password"
          autoComplete="new-password"
        />
        <Button type="submit" className="w-full" disabled={form.formState.isSubmitting}>
          {form.formState.isSubmitting ? "Đang lưu…" : "Đổi mật khẩu"}
        </Button>
      </FieldGroup>
    </form>
  );
}
