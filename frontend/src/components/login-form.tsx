"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { FormInputField } from "@/components/form-fields";
import { Button } from "@/components/ui/button";
import { FieldGroup } from "@/components/ui/field";

const loginSchema = z.object({
  email: z.email("Email không hợp lệ"),
  password: z.string().min(1, "Vui lòng nhập mật khẩu"),
});

export type LoginValues = z.infer<typeof loginSchema>;

type LoginFormProps = {
  onSubmit: (values: LoginValues) => Promise<void>;
};

// Form đăng nhập cán bộ. Access token do API trả được giữ trong bộ nhớ (access-token-manager), form không tự lưu token.
export function LoginForm({ onSubmit }: LoginFormProps) {
  const form = useForm<LoginValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: { email: "", password: "" },
  });

  return (
    <form onSubmit={form.handleSubmit(onSubmit)} noValidate>
      <FieldGroup>
        <FormInputField control={form.control} name="email" label="Email" type="email" autoComplete="username" />
        <FormInputField
          control={form.control}
          name="password"
          label="Mật khẩu"
          type="password"
          autoComplete="current-password"
        />
        <Button type="submit" className="w-full" disabled={form.formState.isSubmitting}>
          {form.formState.isSubmitting ? "Đang đăng nhập…" : "Đăng nhập"}
        </Button>
      </FieldGroup>
    </form>
  );
}
