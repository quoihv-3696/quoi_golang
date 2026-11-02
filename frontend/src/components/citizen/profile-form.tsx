"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";

import { FormInputField, FormSelectField } from "@/components/form-fields";
import { Button } from "@/components/ui/button";
import { FieldGroup } from "@/components/ui/field";
import {
  type CitizenField,
  type CitizenValues,
  editCitizenSchema,
  GENDER_OPTIONS,
  today,
} from "@/components/users/citizen-schema";
import { applyFieldErrors } from "@/components/users/form-errors";
import { type ApiError, isStaleUpdate } from "@/lib/api-client";
import { type CitizenProfile, updateCitizenProfile } from "@/lib/citizen-profile";

type InputProps = Pick<React.ComponentProps<"input">, "type" | "autoComplete" | "inputMode" | "max">;
const FIELDS: readonly CitizenField[] = [
  "full_name",
  "date_of_birth",
  "gender",
  "phone",
  "email",
  "permanent_address",
  "address",
];

type ProfileFormProps = {
  profile: CitizenProfile;
  onSaved: (profile: CitizenProfile) => void;
  onCancel: () => void;
  // 409 stale_update: hồ sơ đã sửa ở nơi khác; nơi gọi tải lại rồi dựng lại form từ bản mới và báo cho người dùng.
  onStale: (err: ApiError) => Promise<void>;
};

// Form sửa hồ sơ trên trang công dân (không có CCCD và mật khẩu). updated_at được ghim lúc dựng form để khóa lạc quan so
// với bản người dùng đang nhìn; chỉ dựng lại form (key mới) mới đọc updated_at mới.
export function ProfileForm({ profile, onSaved, onCancel, onStale }: ProfileFormProps) {
  const [loadedUpdatedAt] = useState(() => profile.updated_at ?? "");
  const form = useForm<CitizenValues>({
    resolver: zodResolver(editCitizenSchema),
    defaultValues: {
      citizen_id_number: profile.citizen_id_number ?? "",
      full_name: profile.full_name ?? "",
      date_of_birth: profile.date_of_birth ?? "",
      gender: (profile.gender as CitizenValues["gender"] | undefined) ?? undefined,
      phone: profile.phone ?? "",
      email: profile.email ?? "",
      permanent_address: profile.permanent_address ?? "",
      address: profile.address ?? "",
      password: "",
      confirm_password: "",
    },
  });

  async function submit(v: CitizenValues) {
    try {
      const saved = await updateCitizenProfile({
        full_name: v.full_name,
        date_of_birth: v.date_of_birth,
        gender: v.gender,
        phone: v.phone,
        email: v.email,
        permanent_address: v.permanent_address,
        address: v.address || null,
        updated_at: loadedUpdatedAt,
      });
      toast.success("Đã lưu thông tin cá nhân.");
      onSaved(saved);
    } catch (err) {
      // Nơi gọi tải lại rồi tự báo (form dựng lại hay giữ nguyên tùy tải lại được không); chờ xong mới mở lại nút Lưu.
      if (isStaleUpdate(err)) return onStale(err as ApiError);
      // 422 / 409 trùng email, SĐT: giữ nguyên nội dung đã nhập, gắn lỗi vào đúng ô.
      if (applyFieldErrors(form, err, FIELDS)) {
        toast.error("Vui lòng kiểm tra lại các ô báo lỗi.");
        return;
      }
      toast.error(err instanceof Error ? err.message : "Chưa lưu được thông tin cá nhân.");
    }
  }

  const input = (name: CitizenField, label: string, props: InputProps = {}) => (
    <FormInputField control={form.control} name={name} label={label} {...props} />
  );

  return (
    <form onSubmit={form.handleSubmit(submit)} noValidate className="flex flex-col gap-6">
      <FieldGroup className="grid gap-4 md:grid-cols-2">
        {input("full_name", "Họ và tên", { autoComplete: "name" })}
        {input("date_of_birth", "Ngày sinh", { type: "date", max: today() })}
        <FormSelectField control={form.control} name="gender" label="Giới tính" options={GENDER_OPTIONS} />
        {input("phone", "Số điện thoại", { type: "tel", autoComplete: "tel" })}
        {input("email", "Email", { type: "email", autoComplete: "email" })}
        {input("permanent_address", "Địa chỉ thường trú")}
        {input("address", "Nơi ở hiện tại (nếu khác địa chỉ thường trú)")}
      </FieldGroup>
      <div className="flex gap-2">
        <Button type="submit" disabled={form.formState.isSubmitting}>
          {form.formState.isSubmitting ? "Đang lưu…" : "Lưu thay đổi"}
        </Button>
        <Button type="button" variant="ghost" onClick={onCancel} disabled={form.formState.isSubmitting}>
          Hủy
        </Button>
      </div>
    </form>
  );
}
