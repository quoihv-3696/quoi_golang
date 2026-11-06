"use client";

import { type Control, Controller, useWatch } from "react-hook-form";

import { FormInputField, FormSelectField, RequiredMark } from "@/components/form-fields";
import { Field, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { applyInputId, type ApplyValues, textMaxLength } from "@/lib/application-schema";
import type { ServiceFormField } from "@/lib/service-catalog";
import { runeCount } from "@/lib/text-length";

const TEXTAREA_CLASS =
  "min-h-24 w-full rounded-lg border border-input bg-transparent px-2.5 py-2 text-base outline-none transition-colors placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive aria-invalid:ring-3 aria-invalid:ring-destructive/20 md:text-sm dark:bg-input/30";

// Một ô của biểu mẫu nộp hồ sơ theo kiểu trường của dịch vụ (trừ file: xem ApplyFileField). Tên ô trong form là key trường.
export function ApplyField({ control, field }: { control: Control<ApplyValues>; field: ServiceFormField }) {
  const common = {
    id: applyInputId(field.key),
    control,
    name: field.key,
    label: field.label,
    description: field.help,
    required: field.required,
  };
  switch (field.type) {
    case "select":
      return <FormSelectField {...common} options={(field.options ?? []).map((o) => ({ value: o, label: o }))} />;
    case "number":
      return (
        <FormInputField {...common} type="number" inputMode="decimal" step="any" min={field.min} max={field.max} />
      );
    case "date":
      return <FormInputField {...common} type="date" />;
    case "email":
      return <FormInputField {...common} type="email" autoComplete="email" />;
    case "phone":
      return <FormInputField {...common} type="tel" autoComplete="tel" inputMode="tel" />;
    case "textarea":
      return <ApplyText control={control} field={field} multiline />;
    case "checkbox":
      return <ApplyCheckbox control={control} field={field} />;
    default:
      return <ApplyText control={control} field={field} />;
  }
}

// Bộ đếm ký tự theo cách server đếm (sau trim, theo rune). Không đặt maxLength trên ô nhập vì nó đếm theo UTF-16 nên cắt
// sớm các ký tự ngoài BMP (emoji); vượt giới hạn thì schema báo lỗi khi nộp.
function CharCounter({ control, name, max }: { control: Control<ApplyValues>; name: string; max: number }) {
  const value = useWatch({ control, name });
  const length = runeCount(typeof value === "string" ? value : "");
  return (
    <span className={length > max ? "text-destructive" : undefined}>
      {length}/{max}
    </span>
  );
}

// Ô text / textarea: nhãn, ô nhập, mô tả, bộ đếm ký tự và lỗi.
function ApplyText({
  control,
  field: f,
  multiline = false,
}: {
  control: Control<ApplyValues>;
  field: ServiceFormField;
  multiline?: boolean;
}) {
  const id = applyInputId(f.key);
  const max = textMaxLength(f);
  return (
    <Controller
      control={control}
      name={f.key}
      render={({ field, fieldState }) => {
        const value = typeof field.value === "string" ? field.value : "";
        return (
          <Field data-invalid={fieldState.invalid}>
            <FieldLabel htmlFor={id}>
              {f.label}
              {f.required && <RequiredMark />}
            </FieldLabel>
            {multiline ? (
              <textarea
                {...field}
                id={id}
                value={value}
                rows={4}
                className={TEXTAREA_CLASS}
                aria-invalid={fieldState.invalid}
              />
            ) : (
              <Input {...field} id={id} type="text" value={value} aria-invalid={fieldState.invalid} />
            )}
            <FieldDescription className="flex justify-between gap-2">
              <span>{f.help}</span>
              <CharCounter control={control} name={f.key} max={max} />
            </FieldDescription>
            {fieldState.invalid && <FieldError errors={[fieldState.error]} />}
          </Field>
        );
      }}
    />
  );
}

function ApplyCheckbox({ control, field: f }: { control: Control<ApplyValues>; field: ServiceFormField }) {
  return (
    <Controller
      control={control}
      name={f.key}
      render={({ field, fieldState }) => (
        <Field data-invalid={fieldState.invalid}>
          <div className="flex items-start gap-2">
            <input
              type="checkbox"
              id={applyInputId(f.key)}
              name={field.name}
              ref={field.ref}
              checked={field.value === true}
              onChange={(event) => field.onChange(event.target.checked)}
              onBlur={field.onBlur}
              aria-invalid={fieldState.invalid}
              className="accent-primary mt-0.5 size-4 shrink-0"
            />
            <FieldLabel htmlFor={applyInputId(f.key)}>
              {f.label}
              {f.required && <RequiredMark />}
            </FieldLabel>
          </div>
          {f.help && <FieldDescription>{f.help}</FieldDescription>}
          {fieldState.invalid && <FieldError errors={[fieldState.error]} />}
        </Field>
      )}
    />
  );
}
