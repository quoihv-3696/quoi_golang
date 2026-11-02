"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useForm } from "react-hook-form";
import { toast } from "sonner";
import { z } from "zod";

import { FormInputField, FormSelectField } from "@/components/form-fields";
import { Button } from "@/components/ui/button";
import { FieldGroup } from "@/components/ui/field";
import { useSignedInRedirect } from "@/hooks/use-signed-in-redirect";
import { registerCitizen } from "@/lib/citizen-auth";
import { CITIZEN_LOGIN } from "@/lib/citizen-paths";

const GENDER_OPTIONS = [
  { value: "male", label: "Nam" },
  { value: "female", label: "Nữ" },
  { value: "other", label: "Khác" },
] as const;

// Ngày hôm nay dạng YYYY-MM-DD theo giờ máy người dùng (để chặn ngày sinh ở tương lai trước khi gửi).
const today = () => new Intl.DateTimeFormat("en-CA").format(new Date());

// Khớp validateRegister ở backend; backend vẫn kiểm lại và chuẩn hóa SĐT (+84, khoảng trắng...).
const registerSchema = z
  .object({
    citizen_id_number: z
      .string()
      .trim()
      .regex(/^\d{12}$/, "Số CCCD gồm đúng 12 chữ số"),
    full_name: z.string().trim().min(1, "Vui lòng nhập họ tên").max(255, "Họ tên quá dài"),
    date_of_birth: z
      .string()
      .min(1, "Vui lòng chọn ngày sinh")
      .refine((v) => v >= "1900-01-01" && v <= today(), "Ngày sinh không hợp lệ"),
    gender: z.enum(["male", "female", "other"], "Vui lòng chọn giới tính"),
    phone: z
      .string()
      .trim()
      .regex(/^[0+][0-9 .-]{7,19}$/, "Số điện thoại không hợp lệ"),
    email: z.string().trim().pipe(z.email("Email không hợp lệ")),
    permanent_address: z.string().trim().min(1, "Vui lòng nhập địa chỉ thường trú").max(500, "Địa chỉ quá dài"),
    address: z.string().trim().max(500, "Địa chỉ quá dài"),
    password: z
      .string()
      .refine((v) => [...v].length >= 8, "Mật khẩu tối thiểu 8 ký tự")
      .refine((v) => new TextEncoder().encode(v).length <= 72, "Mật khẩu tối đa 72 byte"),
    confirm_password: z.string(),
  })
  .refine((v) => v.password === v.confirm_password, {
    path: ["confirm_password"],
    message: "Nhập lại mật khẩu không khớp",
  });

type RegisterValues = z.infer<typeof registerSchema>;
type RegisterField = keyof RegisterValues;
type InputProps = Pick<React.ComponentProps<"input">, "type" | "autoComplete" | "inputMode" | "max">;

// Form đăng ký công dân. Đăng ký xong tự đăng nhập; useSignedInRedirect chuyển về ?next= (mặc định trang chủ).
export function CitizenRegisterForm() {
  const router = useRouter();
  const nextQuery = useSignedInRedirect();
  const form = useForm<RegisterValues>({
    resolver: zodResolver(registerSchema),
    defaultValues: {
      citizen_id_number: "",
      full_name: "",
      date_of_birth: "",
      phone: "",
      email: "",
      permanent_address: "",
      address: "",
      password: "",
      confirm_password: "",
    },
  });

  async function submit(v: RegisterValues) {
    const result = await registerCitizen({
      citizen_id_number: v.citizen_id_number,
      full_name: v.full_name,
      date_of_birth: v.date_of_birth,
      gender: v.gender,
      phone: v.phone,
      email: v.email,
      permanent_address: v.permanent_address,
      address: v.address || undefined,
      password: v.password,
    });
    if (result.ok) {
      toast.success(`Đăng ký thành công. Xin chào ${result.fullName}.`);
      return;
    }
    if (result.registered) {
      toast.success("Đăng ký thành công. Vui lòng đăng nhập.");
      router.push(`${CITIZEN_LOGIN}${nextQuery}`);
      return;
    }
    // 422 / 409: gắn lỗi vào đúng ô (vd. CCCD, email, SĐT đã được dùng); lỗi khác báo chung.
    const fields = Object.entries(result.fields).filter(([name]) => name in form.getValues());
    for (const [name, message] of fields) form.setError(name as RegisterField, { message });
    if (fields.length === 0) toast.error(result.message);
  }

  const input = (name: RegisterField, label: string, props: InputProps = {}) => (
    <FormInputField control={form.control} name={name} label={label} {...props} />
  );

  return (
    <form onSubmit={form.handleSubmit(submit)} noValidate>
      <FieldGroup>
        <div className="grid gap-4 sm:grid-cols-2">
          {input("citizen_id_number", "Số CCCD", { inputMode: "numeric", autoComplete: "username" })}
          {input("full_name", "Họ và tên", { autoComplete: "name" })}
          {input("date_of_birth", "Ngày sinh", { type: "date", max: today() })}
          <FormSelectField control={form.control} name="gender" label="Giới tính" options={GENDER_OPTIONS} />
          {input("phone", "Số điện thoại", { type: "tel", autoComplete: "tel" })}
          {input("email", "Email", { type: "email", autoComplete: "email" })}
        </div>
        {input("permanent_address", "Địa chỉ thường trú")}
        {input("address", "Nơi ở hiện tại (nếu khác địa chỉ thường trú)")}
        <div className="grid gap-4 sm:grid-cols-2">
          {input("password", "Mật khẩu", { type: "password", autoComplete: "new-password" })}
          {input("confirm_password", "Nhập lại mật khẩu", { type: "password", autoComplete: "new-password" })}
        </div>
        <Button type="submit" className="w-full" disabled={form.formState.isSubmitting}>
          {form.formState.isSubmitting ? "Đang đăng ký…" : "Đăng ký"}
        </Button>
        <p className="text-muted-foreground text-center text-sm">
          Đã có tài khoản?{" "}
          <Link href={`${CITIZEN_LOGIN}${nextQuery}`} className="text-foreground underline underline-offset-4">
            Đăng nhập
          </Link>
        </p>
      </FieldGroup>
    </form>
  );
}
