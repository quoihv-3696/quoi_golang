"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { toast } from "sonner";

import { servicePath } from "@/components/service-types/service-type-paths";
import { FormFieldsEditor } from "@/components/service-types/form-fields-editor";
import { type FieldRow, rowFromField, rowToField, validateRows } from "@/components/service-types/form-fields-model";
import { FormSwitchField, FormTextareaField } from "@/components/service-types/form-controls";
import {
  SERVICE_TYPE_FIELD_NAMES,
  serviceTypeSchema,
  type ServiceTypeValues,
} from "@/components/service-types/service-type-schema";
import { FormInputField, FormSelectField, type SelectOption } from "@/components/form-fields";
import { Button } from "@/components/ui/button";
import { FieldGroup } from "@/components/ui/field";
import { useRefreshCategories } from "@/components/service-types/use-refresh-categories";
import { ApiError, isStaleUpdate } from "@/lib/api-client";
import { DEPARTMENTS_QUERY_KEY, fetchDepartments } from "@/lib/departments";
import { fetchServiceCategories, SERVICE_CATEGORIES_QUERY_KEY } from "@/lib/service-categories";
import {
  createServiceType,
  type ServiceType,
  type ServiceTypeInput,
  SERVICE_TYPES_QUERY_KEY,
  updateServiceType,
} from "@/lib/service-types";

type ServiceTypeFormProps = {
  // Có service = sửa (gửi kèm updated_at đã đọc); không có = tạo mới.
  service?: ServiceType;
  // Manager chỉ xem: mọi ô bị khóa, không có nút lưu.
  readOnly?: boolean;
  // Chọn sẵn nhóm khi tạo mới (đi từ trang một nhóm sang); bỏ qua khi sửa.
  defaultCategoryId?: number;
};

// Thêm giá trị đang chọn nếu danh sách (vd. manager chỉ thấy phòng mình) không có, để ô chọn không hiện số id trần.
function withCurrent(options: SelectOption[], current?: { id?: number; name?: string }): SelectOption[] {
  if (!current?.id || options.some((o) => o.value === String(current.id))) return options;
  return [...options, { value: String(current.id), label: current.name ?? String(current.id) }];
}

// Form dịch vụ + editor trường thông tin. Trang chi tiết gắn key = updated_at nên khi dữ liệu mới hơn (sau 409 "bị sửa
// ở nơi khác") form được dựng lại từ bản vừa tải.
export function ServiceTypeForm({ service, readOnly = false, defaultCategoryId }: ServiceTypeFormProps) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const refreshCategories = useRefreshCategories();
  const [rows, setRows] = useState<FieldRow[]>(() => (service?.form_fields ?? []).map(rowFromField));
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const categories = useQuery({ queryKey: SERVICE_CATEGORIES_QUERY_KEY, queryFn: fetchServiceCategories });
  const departments = useQuery({
    queryKey: [...DEPARTMENTS_QUERY_KEY, "options"],
    queryFn: () => fetchDepartments({ page: "1", size: "100" }),
  });
  // Lỗi của editor khóa theo vị trí dòng (form_fields[i]): thêm / xóa / đổi chỗ dòng thì bỏ lỗi cũ để không hiện nhầm dòng.
  const changeRows = (next: FieldRow[]) => {
    if (next.length !== rows.length || next.some((row, i) => row.uid !== rows[i].uid)) setFieldErrors({});
    setRows(next);
  };
  const form = useForm<ServiceTypeValues>({
    resolver: zodResolver(serviceTypeSchema),
    defaultValues: {
      code: service?.code ?? "",
      name: service?.name ?? "",
      category_id: service?.category?.id
        ? String(service.category.id)
        : defaultCategoryId
          ? String(defaultCategoryId)
          : undefined,
      department_id: service?.department?.id ? String(service.department.id) : undefined,
      processing_time_days: String(service?.processing_time_days ?? 5),
      fee: String(service?.fee ?? 0),
      is_active: service?.is_active ?? true,
      description: service?.description ?? "",
      requirements: service?.requirements ?? "",
    },
  });
  const departmentId = useWatch({ control: form.control, name: "department_id" });
  const dropsAssignees =
    Boolean(service?.id) && (service?.assignee_count ?? 0) > 0 && departmentId !== String(service?.department?.id);

  const categoryOptions = withCurrent(
    (categories.data ?? []).map((c) => ({ value: String(c.id), label: c.name ?? "" })),
    service?.category,
  );
  const departmentOptions = withCurrent(
    (departments.data?.rows ?? []).map((d) => ({ value: String(d.id), label: d.name ?? "" })),
    service?.department,
  );

  // Ô số sai trong editor: báo tại ô và không gửi. Chạy cả khi ô chính lỗi (handleSubmit onInvalid) để hiện đủ lỗi một lần.
  const checkRows = () => {
    const errors = validateRows(rows);
    setFieldErrors(errors);
    return Object.keys(errors).length === 0;
  };

  async function submit(values: ServiceTypeValues) {
    if (!checkRows()) {
      toast.error("Vui lòng kiểm tra lại các ô báo lỗi.");
      return;
    }
    const input: ServiceTypeInput = {
      code: values.code,
      name: values.name,
      category_id: Number(values.category_id),
      department_id: Number(values.department_id),
      processing_time_days: Number(values.processing_time_days),
      fee: Number(values.fee),
      is_active: values.is_active,
      description: values.description || null,
      requirements: values.requirements || null,
      form_fields: rows.map(rowToField),
    };
    try {
      const saved = service?.id
        ? await updateServiceType(service.id, { ...input, updated_at: service.updated_at ?? "" })
        : await createServiceType(input);
      toast.success(service ? "Đã lưu dịch vụ." : "Đã tạo dịch vụ.");
      await refreshCategories(); // số dịch vụ của nhóm đổi khi tạo / chuyển nhóm
      if (!service && saved.id) router.push(servicePath(input.category_id, saved.id));
    } catch (err) {
      const fields = err instanceof ApiError ? err.fields : {};
      const known = SERVICE_TYPE_FIELD_NAMES.filter((name) => fields[name]);
      for (const name of known) form.setError(name, { message: fields[name] });
      const editor = Object.fromEntries(Object.entries(fields).filter(([name]) => name.startsWith("form_fields")));
      setFieldErrors(editor);
      if (known.length === 0 && Object.keys(editor).length === 0) {
        // 409 stale_update ("vừa được sửa ở nơi khác"): tải lại, form dựng lại từ bản mới nhất khi updated_at đã đổi.
        const stale = isStaleUpdate(err);
        toast.error(err instanceof Error ? err.message : "Chưa lưu được dịch vụ.", {
          description: stale
            ? "Đã tải lại dữ liệu mới nhất; các thay đổi chưa lưu của bạn bị bỏ, vui lòng sửa lại."
            : undefined,
        });
        // Chỉ tải lại khi bản ghi bị sửa ở nơi khác; lỗi khác giữ nguyên form và nội dung đã nhập.
        if (stale) await queryClient.invalidateQueries({ queryKey: SERVICE_TYPES_QUERY_KEY });
      } else {
        toast.error("Vui lòng kiểm tra lại các ô báo lỗi.");
      }
    }
  }

  const c = form.control;
  return (
    <form onSubmit={form.handleSubmit(submit, checkRows)} noValidate className="flex flex-col gap-6">
      <FieldGroup className="grid gap-4 md:grid-cols-2">
        <FormInputField control={c} name="code" label="Mã dịch vụ" autoComplete="off" disabled={readOnly} />
        <FormInputField control={c} name="name" label="Tên dịch vụ" autoComplete="off" disabled={readOnly} />
        <FormSelectField
          control={c}
          name="category_id"
          label="Nhóm dịch vụ"
          options={categoryOptions}
          disabled={readOnly}
        />
        <FormSelectField
          control={c}
          name="department_id"
          label="Phòng ban tiếp nhận"
          options={departmentOptions}
          disabled={readOnly}
        />
        <FormInputField
          control={c}
          name="processing_time_days"
          label="Thời hạn xử lý (ngày)"
          type="number"
          disabled={readOnly}
        />
        <FormInputField control={c} name="fee" label="Lệ phí (đồng, 0 = miễn phí)" type="number" disabled={readOnly} />
        <FormTextareaField control={c} name="description" label="Mô tả" disabled={readOnly} />
        <FormTextareaField
          control={c}
          name="requirements"
          label="Ghi chú hồ sơ (văn bản tự do, không phải trường nhập)"
          disabled={readOnly}
        />
        <FormSwitchField control={c} name="is_active" label="Đang nhận hồ sơ" disabled={readOnly} />
      </FieldGroup>
      <FormFieldsEditor rows={rows} onChange={changeRows} errors={fieldErrors} readOnly={readOnly} />
      {dropsAssignees && (
        <p
          role="status"
          className="rounded-lg border border-amber-500/50 bg-amber-50 p-3 text-sm text-amber-800 dark:bg-amber-950/30 dark:text-amber-200"
        >
          Đổi phòng ban tiếp nhận sẽ bỏ toàn bộ {service?.assignee_count} cán bộ phụ trách hiện tại. Hồ sơ đã nộp vẫn do
          phòng cũ xử lý.
        </p>
      )}
      {!readOnly && (
        <div className="flex gap-2">
          <Button type="submit" disabled={form.formState.isSubmitting}>
            {form.formState.isSubmitting ? "Đang lưu…" : service ? "Lưu thay đổi" : "Tạo dịch vụ"}
          </Button>
        </div>
      )}
    </form>
  );
}
