"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import Link from "next/link";
import { useForm } from "react-hook-form";
import { toast } from "sonner";
import { z } from "zod";

import { LockedNotice } from "@/components/locked-notice";
import { FormInputField } from "@/components/form-fields";
import { Button } from "@/components/ui/button";
import { FieldGroup } from "@/components/ui/field";
import { useSignedInRedirect } from "@/hooks/use-signed-in-redirect";
import { loginCitizen } from "@/lib/citizen-auth";
import { CITIZEN_REGISTER } from "@/lib/citizen-paths";

const loginSchema = z.object({
  citizen_id_number: z
    .string()
    .trim()
    .regex(/^\d{12}$/, "Số CCCD gồm đúng 12 chữ số"),
  password: z.string().min(1, "Vui lòng nhập mật khẩu"),
});

type LoginValues = z.infer<typeof loginSchema>;

// Form đăng nhập công dân bằng số CCCD. Đăng nhập xong useSignedInRedirect chuyển về ?next= (mặc định trang chủ).
export function CitizenLoginForm() {
  const nextQuery = useSignedInRedirect();
  const form = useForm<LoginValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: { citizen_id_number: "", password: "" },
  });

  async function submit(values: LoginValues) {
    const result = await loginCitizen(values);
    // 401 sai CCCD / mật khẩu, 403 bị khóa, 429 sai quá nhiều lần: API đã có thông báo tiếng Việt.
    if (!result.ok) toast.error(result.message);
    else toast.success(`Xin chào ${result.fullName}.`);
  }

  return (
    <form onSubmit={form.handleSubmit(submit)} noValidate>
      <LockedNotice />
      <FieldGroup>
        <FormInputField
          control={form.control}
          name="citizen_id_number"
          label="Số CCCD"
          inputMode="numeric"
          autoComplete="username"
        />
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
        <p className="text-muted-foreground text-center text-sm">
          Chưa có tài khoản?{" "}
          <Link href={`${CITIZEN_REGISTER}${nextQuery}`} className="text-foreground underline underline-offset-4">
            Đăng ký
          </Link>
        </p>
      </FieldGroup>
    </form>
  );
}
