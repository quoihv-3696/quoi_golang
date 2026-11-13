"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { toast } from "sonner";

import { FormInputField, FormSelectField, type SelectOption } from "@/components/form-fields";
import { Button } from "@/components/ui/button";
import { FieldGroup } from "@/components/ui/field";
import { isStaleUpdate } from "@/lib/api-client";
import { applyFieldErrors, staleDescription } from "@/components/users/form-errors";
import { CreatedAccountDialog, GeneratePasswordButton } from "@/components/users/issued-login-dialog";
import { createStaffSchema, editStaffSchema, type StaffField, type StaffValues } from "@/components/users/staff-schema";
import { staffPath } from "@/components/users/user-paths";
import { PASSWORD_HINT } from "@/lib/account-password";
import { STAFF_ROLE_LABELS, STAFF_ROLES } from "@/lib/admin-roles";
import { DEPARTMENTS_QUERY_KEY, fetchAllDepartments } from "@/lib/departments";
import {
  type AdminStaff,
  createAdminStaff,
  type StaffProfileInput,
  STAFF_ADMIN_QUERY_KEY,
  updateAdminStaff,
} from "@/lib/staff-admin";

const ROLE_OPTIONS: SelectOption[] = STAFF_ROLES.map((value) => ({ value, label: STAFF_ROLE_LABELS[value] }));
const FIELDS: readonly StaffField[] = ["email", "full_name", "role", "department_id", "phone", "address", "password"];

type StaffFormProps = {
  // Có staff = sửa (email không đổi được, gửi kèm updated_at lúc form được dựng); không có = tạo mới.
  staff?: AdminStaff;
  // Tài khoản đang sửa là chính admin đang đăng nhập: không đổi được vai trò của mình.
  isSelf?: boolean;
  // Gọi sau khi lưu xong hoặc sau khi tải lại vì 409 "bị sửa ở nơi khác": trang chi tiết dựng lại form từ bản mới nhất.
  onRebuild?: () => void;
};

// Form cán bộ. Super admin không thuộc phòng ban nào nên chọn vai trò này thì ô phòng ban ẩn và giá trị của nó bị
// bỏ qua khi gửi. updated_at được ghim lúc dựng form: khóa / mở khóa / cấp lại mật khẩu tải lại dữ liệu nhưng không dựng lại
// form và không đổi updated_at, nên lần lưu vẫn so với bản người dùng đang nhìn; form chỉ dựng lại qua onRebuild.
export function StaffForm({ staff, isSelf = false, onRebuild }: StaffFormProps) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const editing = Boolean(staff?.id);
  const [loadedUpdatedAt] = useState(() => staff?.updated_at ?? "");
  // Tài khoản vừa tạo: hiện dialog thông tin đăng nhập để sao chép, đóng dialog mới sang trang chi tiết.
  const [created, setCreated] = useState<{ id: number; email: string; password: string } | null>(null);
  const departments = useQuery({
    queryKey: [...DEPARTMENTS_QUERY_KEY, "all"],
    queryFn: fetchAllDepartments,
  });
  const form = useForm<StaffValues>({
    resolver: zodResolver(editing ? editStaffSchema : createStaffSchema),
    defaultValues: {
      email: staff?.email ?? "",
      full_name: staff?.full_name ?? "",
      role: staff?.role ?? "staff",
      department_id: staff?.department?.id ? String(staff.department.id) : "",
      phone: staff?.phone ?? "",
      address: staff?.address ?? "",
      password: "",
      confirm_password: "",
    },
  });
  const role = useWatch({ control: form.control, name: "role" });

  const options: SelectOption[] = (departments.data ?? []).map((d) => ({
    value: String(d.id),
    label: d.name ?? "",
  }));
  // Phòng hiện tại luôn có trong danh sách để ô chọn không hiện số id trần (kể cả khi vượt trang đầu của danh sách).
  const current = staff?.department;
  if (current?.id && !options.some((o) => o.value === String(current.id))) {
    options.push({ value: String(current.id), label: current.name ?? String(current.id) });
  }

  async function submit(v: StaffValues) {
    const profile: StaffProfileInput = {
      full_name: v.full_name,
      role: v.role,
      phone: v.phone || null,
      address: v.address || null,
      department_id: v.role === "super_admin" ? null : Number(v.department_id),
    };
    try {
      if (staff?.id) {
        await updateAdminStaff(staff.id, { ...profile, updated_at: loadedUpdatedAt });
        toast.success("Đã lưu tài khoản cán bộ.");
        await queryClient.invalidateQueries({ queryKey: STAFF_ADMIN_QUERY_KEY });
        onRebuild?.();
        return;
      }
      const res = await createAdminStaff({ ...profile, email: v.email, password: v.password });
      await queryClient.invalidateQueries({ queryKey: STAFF_ADMIN_QUERY_KEY });
      toast.success("Đã tạo tài khoản cán bộ.");
      if (res.id) setCreated({ id: res.id, email: res.email ?? v.email, password: v.password });
    } catch (err) {
      if (applyFieldErrors(form, err, FIELDS)) {
        toast.error("Vui lòng kiểm tra lại các ô báo lỗi.");
        return;
      }
      // 409 (bị sửa ở nơi khác, đang giữ hồ sơ chưa trả, đang là trưởng phòng, super admin cuối cùng…): hiện nguyên
      // thông báo của API; tải lại để form dựng lại từ bản mới nhất nếu updated_at đã đổi.
      toast.error(err instanceof Error ? err.message : "Chưa lưu được tài khoản cán bộ.", {
        description: staleDescription(err),
      });
      if (!isStaleUpdate(err)) return;
      await queryClient.invalidateQueries({ queryKey: STAFF_ADMIN_QUERY_KEY });
      onRebuild?.();
    }
  }

  const c = form.control;
  return (
    <form onSubmit={form.handleSubmit(submit)} noValidate className="flex flex-col gap-6">
      <FieldGroup className="grid gap-4 md:grid-cols-2">
        {!editing && (
          <FormInputField control={c} name="email" label="Email đăng nhập" type="email" autoComplete="off" />
        )}
        <FormInputField control={c} name="full_name" label="Họ và tên" autoComplete="off" />
        {isSelf ? (
          // Ô chọn bị khóa sẽ không gửi giá trị nên hiện vai trò dạng chữ; API vẫn chặn tự đổi vai trò (422 ở ô role).
          <div className="flex flex-col gap-1">
            <span className="text-sm leading-snug font-medium">Vai trò</span>
            <span className="text-sm">{STAFF_ROLE_LABELS[role]}</span>
            <span className="text-muted-foreground text-sm">Không thể tự đổi vai trò của chính mình.</span>
          </div>
        ) : (
          <FormSelectField control={c} name="role" label="Vai trò" options={ROLE_OPTIONS} />
        )}
        {role !== "super_admin" && (
          <FormSelectField
            control={c}
            name="department_id"
            label="Phòng ban"
            options={options}
            placeholder="Chọn phòng ban…"
          />
        )}
        <FormInputField control={c} name="phone" label="Số điện thoại" type="tel" autoComplete="off" />
        <FormInputField control={c} name="address" label="Địa chỉ" autoComplete="off" />
        {!editing && (
          <>
            <FormInputField
              control={c}
              name="password"
              label="Mật khẩu tạm thời"
              description={PASSWORD_HINT}
              type="password"
              autoComplete="new-password"
            />
            <FormInputField
              control={c}
              name="confirm_password"
              label="Nhập lại mật khẩu"
              type="password"
              autoComplete="new-password"
            />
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
          title="Đã tạo tài khoản cán bộ"
          login={{ label: "Email", value: created.email }}
          password={created.password}
          emailTo={created.email}
          onClose={() => {
            setCreated(null);
            router.push(staffPath(created.id));
          }}
        />
      )}
    </form>
  );
}
