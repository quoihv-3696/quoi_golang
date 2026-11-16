"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";

import { FormInputField, FormSelectField } from "@/components/form-fields";
import { Button } from "@/components/ui/button";
import { FieldGroup } from "@/components/ui/field";
import {
  type CitizenField,
  type CitizenValues,
  createCitizenSchema,
  editCitizenSchema,
  GENDER_OPTIONS,
  today,
} from "@/components/users/citizen-schema";
import { isStaleUpdate } from "@/lib/api-client";
import { applyFieldErrors, staleDescription } from "@/components/users/form-errors";
import { CreatedAccountDialog, GeneratePasswordButton } from "@/components/users/issued-login-dialog";
import { citizenPath } from "@/components/users/user-paths";
import { PASSWORD_HINT } from "@/lib/account-password";
import {
  type AdminCitizenDetail,
  CITIZEN_ADMIN_QUERY_KEY,
  createAdminCitizen,
  updateAdminCitizen,
} from "@/lib/citizen-admin";

type InputProps = Pick<React.ComponentProps<"input">, "type" | "autoComplete" | "inputMode" | "max">;
const FIELDS: readonly CitizenField[] = [
  "citizen_id_number",
  "full_name",
  "date_of_birth",
  "gender",
  "phone",
  "email",
  "permanent_address",
  "address",
  "password",
];

// Form công dân: có citizen = sửa hồ sơ (không có CCCD và mật khẩu: CCCD chỉ xem ở thông tin); không có = tạo mới.
// updated_at (phiên bản hồ sơ cho khóa lạc quan) được ghim lúc dựng form: khóa / mở khóa / cấp lại mật khẩu tải lại dữ
// liệu nhưng không dựng lại form và không đổi updated_at, nên lần lưu vẫn so với bản người dùng đang nhìn (ai khác sửa
// trong lúc đó → 409 stale_update); form chỉ dựng lại (đọc updated_at mới) qua onRebuild.
export function CitizenForm({ citizen, onRebuild }: { citizen?: AdminCitizenDetail; onRebuild?: () => void }) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const editing = Boolean(citizen?.id);
  const [loadedUpdatedAt] = useState(() => citizen?.updated_at ?? "");
  // Tài khoản vừa tạo: hiện dialog thông tin đăng nhập để sao chép, đóng dialog mới sang trang chi tiết.
  const [created, setCreated] = useState<{ id: number; cccd: string; email: string; password: string } | null>(null);
  const form = useForm<CitizenValues>({
    resolver: zodResolver(editing ? editCitizenSchema : createCitizenSchema),
    defaultValues: {
      citizen_id_number: citizen?.citizen_id_number ?? "",
      full_name: citizen?.full_name ?? "",
      date_of_birth: citizen?.date_of_birth ?? "",
      gender: (citizen?.gender as CitizenValues["gender"] | undefined) ?? undefined,
      phone: citizen?.phone ?? "",
      email: citizen?.email ?? "",
      permanent_address: citizen?.permanent_address ?? "",
      address: citizen?.address ?? "",
      password: "",
      confirm_password: "",
    },
  });

  async function submit(v: CitizenValues) {
    try {
      if (citizen?.id) {
        await updateAdminCitizen(citizen.id, {
          full_name: v.full_name,
          date_of_birth: v.date_of_birth,
          gender: v.gender,
          phone: v.phone,
          email: v.email,
          permanent_address: v.permanent_address,
          address: v.address || null,
          updated_at: loadedUpdatedAt,
        });
        toast.success("Đã lưu hồ sơ công dân.");
        await queryClient.invalidateQueries({ queryKey: CITIZEN_ADMIN_QUERY_KEY });
        onRebuild?.();
        return;
      }
      const res = await createAdminCitizen({
        citizen_id_number: v.citizen_id_number,
        password: v.password,
        full_name: v.full_name,
        date_of_birth: v.date_of_birth,
        gender: v.gender,
        permanent_address: v.permanent_address,
        phone: v.phone,
        email: v.email,
        address: v.address || undefined,
      });
      await queryClient.invalidateQueries({ queryKey: CITIZEN_ADMIN_QUERY_KEY });
      toast.success("Đã tạo tài khoản công dân.");
      if (res.id) {
        setCreated({
          id: res.id,
          cccd: res.citizen_id_number ?? v.citizen_id_number,
          email: res.email ?? v.email,
          password: v.password,
        });
      }
    } catch (err) {
      if (applyFieldErrors(form, err, FIELDS)) {
        toast.error("Vui lòng kiểm tra lại các ô báo lỗi.");
        return;
      }
      // Gồm 409 "vừa được sửa ở nơi khác": tải lại, form dựng lại từ bản mới nhất nếu updated_at đã đổi.
      toast.error(err instanceof Error ? err.message : "Chưa lưu được hồ sơ công dân.", {
        description: staleDescription(err),
      });
      if (!isStaleUpdate(err)) return;
      await queryClient.invalidateQueries({ queryKey: CITIZEN_ADMIN_QUERY_KEY });
      onRebuild?.();
    }
  }

  const input = (name: CitizenField, label: string, props: InputProps & { description?: string } = {}) => (
    <FormInputField control={form.control} name={name} label={label} {...props} />
  );

  return (
    <form onSubmit={form.handleSubmit(submit)} noValidate className="flex flex-col gap-6">
      <FieldGroup className="grid gap-4 md:grid-cols-2">
        {!editing && input("citizen_id_number", "Số CCCD", { inputMode: "numeric", autoComplete: "off" })}
        {input("full_name", "Họ và tên", { autoComplete: "off" })}
        {input("date_of_birth", "Ngày sinh", { type: "date", max: today() })}
        <FormSelectField control={form.control} name="gender" label="Giới tính" options={GENDER_OPTIONS} />
        {input("phone", "Số điện thoại", { type: "tel", autoComplete: "off" })}
        {input("email", "Email", { type: "email", autoComplete: "off" })}
        {input("permanent_address", "Địa chỉ thường trú")}
        {input("address", "Nơi ở hiện tại (nếu khác địa chỉ thường trú)")}
        {!editing && (
          <>
            {input("password", "Mật khẩu tạm thời", {
              type: "password",
              autoComplete: "new-password",
              description: PASSWORD_HINT,
            })}
            {input("confirm_password", "Nhập lại mật khẩu", {
              type: "password",
              autoComplete: "new-password",
            })}
            <GeneratePasswordButton
              onGenerate={(p) => {
                form.setValue("password", p, { shouldValidate: true });
                form.setValue("confirm_password", p, { shouldValidate: true });
              }}
            />
          </>
        )}
      </FieldGroup>
      <div className="flex gap-2">
        <Button type="submit" disabled={form.formState.isSubmitting}>
          {form.formState.isSubmitting ? "Đang lưu…" : editing ? "Lưu thay đổi" : "Tạo tài khoản"}
        </Button>
      </div>
      {created && (
        <CreatedAccountDialog
          title="Đã tạo tài khoản công dân"
          login={{ label: "Số CCCD", value: created.cccd }}
          password={created.password}
          emailTo={created.email}
          onClose={() => {
            setCreated(null);
            router.push(citizenPath(created.id));
          }}
        />
      )}
    </form>
  );
}
