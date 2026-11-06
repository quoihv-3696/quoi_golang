"use client";

import { type Control, Controller } from "react-hook-form";

import { RequiredMark } from "@/components/form-fields";
import { FileUpload } from "@/components/file-upload";
import { Field, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field";
import { applyInputId, type ApplyValues } from "@/lib/application-schema";
import type { ServiceFormField } from "@/lib/service-catalog";
import { useUploadLimits } from "@/lib/upload-limits";

type ApplyFileFieldProps = {
  control: Control<ApplyValues>;
  field: ServiceFormField;
  // Số tệp đã chọn ở các trường file khác: tổng cả hồ sơ không vượt số tệp tối đa của API.
  othersCount: number;
};

// Ô tệp đính kèm: trường không cho nhiều tệp nhận đúng một tệp; trường nhiều tệp nhận tối đa phần còn lại của hồ sơ.
export function ApplyFileField({ control, field: f, othersCount }: ApplyFileFieldProps) {
  const { maxFiles: maxApplicationFiles } = useUploadLimits();
  const remaining = Math.max(0, maxApplicationFiles - othersCount);
  const maxFiles = f.multiple ? remaining : Math.min(1, remaining);
  return (
    <Controller
      control={control}
      name={f.key}
      render={({ field, fieldState }) => (
        <Field data-invalid={fieldState.invalid}>
          <FieldLabel htmlFor={applyInputId(f.key)}>
            {f.label}
            {f.required && <RequiredMark />}
          </FieldLabel>
          {maxFiles === 0 ? (
            <p id={applyInputId(f.key)} className="text-destructive text-sm">
              Hồ sơ đã đủ {maxApplicationFiles} tệp ở các mục khác nên không thể đính kèm thêm tệp cho mục này. Hãy gỡ
              bớt tệp ở mục khác.
            </p>
          ) : (
            <FileUpload
              id={applyInputId(f.key)}
              ref={field.ref}
              invalid={fieldState.invalid}
              errorId={`${applyInputId(f.key)}-error`}
              value={Array.isArray(field.value) ? field.value : []}
              onChange={field.onChange}
              maxFiles={maxFiles}
              disabled={field.disabled}
            />
          )}
          {f.help && <FieldDescription>{f.help}</FieldDescription>}
          {fieldState.invalid && <FieldError id={`${applyInputId(f.key)}-error`} errors={[fieldState.error]} />}
        </Field>
      )}
    />
  );
}
