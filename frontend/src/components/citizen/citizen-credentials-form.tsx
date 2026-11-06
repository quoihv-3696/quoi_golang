"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useMemo } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";
import { z } from "zod";

import { FormInputField } from "@/components/form-fields";
import { Button } from "@/components/ui/button";
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { loginCitizen } from "@/lib/citizen-auth";

const citizenIdSchema = z
  .string()
  .trim()
  .regex(/^\d{12}$/, "Số CCCD gồm đúng 12 chữ số");

type CredentialValues = { citizen_id_number: string; password: string };

type Props = {
  // Có giá trị: ô CCCD điền sẵn và khóa (hộp thoại đăng nhập lại không được đổi sang tài khoản khác giữa chừng).
  lockedCitizenId?: string;
  // Nội dung thêm dưới nút đăng nhập (liên kết Đăng ký, Đăng nhập tài khoản khác, ...).
  children?: React.ReactNode;
};

// Phần nhập CCCD / mật khẩu của đăng nhập công dân, dùng chung cho trang /login và hộp thoại đăng nhập lại. Đăng nhập
// được thì loginCitizen phát "signed-in" (useCurrentCitizen tải lại /api/me); nơi dùng tự phản ứng với phiên mới.
// Không gọi /api/me trước khi đăng nhập: lời gọi đó trả 401 và lặp lại vòng hết phiên.
export function CitizenCredentialsForm({ lockedCitizenId, children }: Props) {
  const schema = useMemo(
    () =>
      z.object({
        citizen_id_number: lockedCitizenId ? z.string() : citizenIdSchema,
        password: z.string().min(1, "Vui lòng nhập mật khẩu"),
      }),
    [lockedCitizenId],
  );
  const form = useForm<CredentialValues>({
    resolver: zodResolver(schema),
    defaultValues: { citizen_id_number: lockedCitizenId ?? "", password: "" },
  });

  async function submit(values: CredentialValues) {
    const result = await loginCitizen({
      citizen_id_number: lockedCitizenId ?? values.citizen_id_number,
      password: values.password,
    });
    // 401 sai CCCD / mật khẩu, 403 bị khóa, 429 sai quá nhiều lần: API đã có thông báo tiếng Việt.
    if (!result.ok) toast.error(result.message);
    else toast.success(`Xin chào ${result.fullName}.`);
  }

  return (
    <form onSubmit={form.handleSubmit(submit)} noValidate>
      <FieldGroup>
        {lockedCitizenId ? (
          <Field>
            <FieldLabel htmlFor="citizen_id_number">Số CCCD</FieldLabel>
            <Input id="citizen_id_number" value={lockedCitizenId} readOnly disabled autoComplete="username" />
          </Field>
        ) : (
          <FormInputField
            control={form.control}
            name="citizen_id_number"
            label="Số CCCD"
            inputMode="numeric"
            autoComplete="username"
          />
        )}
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
        {children}
      </FieldGroup>
    </form>
  );
}
