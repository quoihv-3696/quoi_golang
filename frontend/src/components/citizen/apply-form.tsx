"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useMemo, useState } from "react";
import { type Resolver, useForm, useWatch } from "react-hook-form";
import { toast } from "sonner";

import { ApplyField } from "@/components/citizen/apply-field";
import { ApplyFileField } from "@/components/citizen/apply-file-field";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { FieldGroup } from "@/components/ui/field";
import { type ApplyValues, buildApplyDefaults, buildApplySchema } from "@/lib/application-schema";
import { newIdempotencyKey, type SubmittedApplication, submitApplication } from "@/lib/application-submit";
import type { ServiceDetail, ServiceFormField } from "@/lib/service-catalog";
import { formatLimitMB, typeListLabel, useUploadLimits } from "@/lib/upload-limits";

type ApplyFormProps = {
  service: ServiceDetail;
  // Nội dung đã nhập trước khi dịch vụ được tải lại (409 stale_update); chỉ những ô còn phù hợp được giữ lại.
  initialValues?: ApplyValues;
  onSubmitted: (application: SubmittedApplication) => void;
  // 409 stale_update / 404: nơi gọi tải lại dịch vụ rồi dựng lại form (key mới) hoặc báo dịch vụ không còn; chờ xong
  // mới mở lại nút Nộp.
  onReload: (values: ApplyValues, message: string, reason: "stale" | "gone") => Promise<void>;
  onPasswordRequired: () => void;
};

const isFull = (f: ServiceFormField) => f.type === "textarea" || f.type === "checkbox";

// Form nộp hồ sơ dựng từ các trường của dịch vụ. Danh sách trường được ghim lúc dựng form: dịch vụ đổi giữa chừng thì
// server trả 409 stale_update và form được dựng lại từ biểu mẫu mới, giữ lại phần còn dùng được.
export function ApplyForm({
  service: loaded,
  initialValues,
  onSubmitted,
  onReload,
  onPasswordRequired,
}: ApplyFormProps) {
  const [service] = useState(loaded);
  // Một khóa cho mỗi lần dựng form: nộp lại sau lỗi mạng / bấm đúp trả về đúng hồ sơ đã tạo thay vì tạo bản thứ hai. Form
  // dựng lại (formVersion đổi) là một lần nộp mới nên có khóa mới.
  const [idempotencyKey] = useState(newIdempotencyKey);
  const limits = useUploadLimits();
  const fields = service.form_fields;
  const schema = useMemo(() => buildApplySchema(fields), [fields]);
  const form = useForm<ApplyValues>({
    // Schema dựng động theo trường dịch vụ nên kiểu input/output của zod không khớp ApplyValues tĩnh.
    resolver: zodResolver(schema) as unknown as Resolver<ApplyValues>,
    defaultValues: buildApplyDefaults(fields, initialValues),
  });
  const watched = useWatch({ control: form.control });
  const fileFields = fields.filter((f) => f.type === "file");
  const fileCount = (f: ServiceFormField) => {
    const v = watched[f.key];
    return Array.isArray(v) ? v.length : 0;
  };
  const totalFiles = fileFields.reduce((sum, f) => sum + fileCount(f), 0);

  async function submit(values: ApplyValues) {
    if (totalFiles > limits.maxFiles) {
      toast.error(`Mỗi hồ sơ chỉ được đính kèm tối đa ${limits.maxFiles} tệp.`);
      return;
    }
    const outcome = await submitApplication(service.id, service.updated_at, fields, values, idempotencyKey);
    if (outcome.ok) return onSubmitted(outcome.data);
    switch (outcome.kind) {
      case "stale":
        return onReload(values, "Biểu mẫu của dịch vụ vừa được cập nhật nên hồ sơ chưa được nộp.", "stale");
      case "gone":
        return onReload(values, outcome.message, "gone");
      case "password":
        return onPasswordRequired();
    }
    // 422 / 413 / 409 conflict: giữ nguyên nội dung đã nhập, gắn lỗi vào đúng ô, thông báo chung bằng toast.
    const keys = Object.keys(outcome.fields);
    keys.forEach((key, i) => form.setError(key, { message: outcome.fields[key] }, { shouldFocus: i === 0 }));
    toast.error(
      keys.length > 0 && outcome.kind === "validation" ? "Vui lòng kiểm tra lại các ô báo lỗi." : outcome.message,
    );
  }

  const sending = form.formState.isSubmitting;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Nộp hồ sơ: {service.name}</CardTitle>
        <CardDescription>
          Các ô có dấu <span className="text-destructive">*</span> là bắt buộc. Tệp đính kèm là{" "}
          {typeListLabel(limits.allowedTypes)}, tối đa {limits.maxFiles} tệp mỗi hồ sơ, mỗi tệp không quá{" "}
          {formatLimitMB(limits.maxFileBytes)}MB.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <form onSubmit={form.handleSubmit(submit)} noValidate className="flex flex-col gap-6">
          <FieldGroup className="grid gap-4 md:grid-cols-2">
            {fields.map((f) => (
              <div key={f.key} className={f.type === "file" || isFull(f) ? "md:col-span-2" : undefined}>
                {f.type === "file" ? (
                  <ApplyFileField control={form.control} field={f} othersCount={totalFiles - fileCount(f)} />
                ) : (
                  <ApplyField control={form.control} field={f} />
                )}
              </div>
            ))}
          </FieldGroup>
          <div className="flex gap-2">
            <Button type="submit" disabled={sending}>
              {sending ? "Đang nộp hồ sơ…" : "Nộp hồ sơ"}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  );
}
