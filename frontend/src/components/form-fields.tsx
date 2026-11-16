"use client";

import { Controller, type Control, type FieldPath, type FieldValues } from "react-hook-form";

import { PasswordInput } from "@/components/password-input";
import { Field, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

// Bộ field dùng chung cho form react-hook-form + zod: label, mô tả và lỗi validate hiển thị cùng một kiểu.
type BaseFieldProps<T extends FieldValues> = {
  control: Control<T>;
  name: FieldPath<T>;
  label: string;
  description?: string;
  disabled?: boolean;
  // Hiện dấu * sau nhãn (việc kiểm tra bắt buộc do schema zod đảm nhiệm).
  required?: boolean;
  // id của ô nhập (mặc định theo tên field).
  id?: string;
};

export function RequiredMark() {
  return (
    <span aria-hidden className="text-destructive">
      *
    </span>
  );
}

type FormInputFieldProps<T extends FieldValues> = BaseFieldProps<T> &
  Pick<
    React.ComponentProps<"input">,
    "type" | "placeholder" | "autoComplete" | "inputMode" | "min" | "max" | "maxLength" | "step"
  >;

export function FormInputField<T extends FieldValues>({
  control,
  name,
  label,
  description,
  disabled,
  required,
  id,
  ...inputProps
}: FormInputFieldProps<T>) {
  return (
    <Controller
      control={control}
      name={name}
      disabled={disabled}
      render={({ field, fieldState }) => (
        <Field data-invalid={fieldState.invalid}>
          <FieldLabel htmlFor={id ?? field.name}>
            {label}
            {required && <RequiredMark />}
          </FieldLabel>
          {inputProps.type === "password" ? (
            <PasswordInput
              {...field}
              {...inputProps}
              id={id ?? field.name}
              value={field.value ?? ""}
              aria-invalid={fieldState.invalid}
            />
          ) : (
            <Input
              {...field}
              {...inputProps}
              id={id ?? field.name}
              value={field.value ?? ""}
              aria-invalid={fieldState.invalid}
            />
          )}
          {description && <FieldDescription>{description}</FieldDescription>}
          {fieldState.invalid && <FieldError errors={[fieldState.error]} />}
        </Field>
      )}
    />
  );
}

export type SelectOption = { value: string; label: string };

type FormSelectFieldProps<T extends FieldValues> = BaseFieldProps<T> & {
  options: readonly SelectOption[];
  placeholder?: string;
};

export function FormSelectField<T extends FieldValues>({
  control,
  name,
  label,
  description,
  disabled,
  required,
  id,
  options,
  placeholder = "Chọn…",
}: FormSelectFieldProps<T>) {
  return (
    <Controller
      control={control}
      name={name}
      disabled={disabled}
      render={({ field, fieldState }) => (
        <Field data-invalid={fieldState.invalid}>
          <FieldLabel htmlFor={id ?? field.name}>
            {label}
            {required && <RequiredMark />}
          </FieldLabel>
          <Select
            items={options}
            name={field.name}
            value={field.value ?? null}
            onValueChange={(value) => field.onChange(value)}
            disabled={field.disabled}
          >
            <SelectTrigger
              id={id ?? field.name}
              className="w-full"
              aria-invalid={fieldState.invalid}
              onBlur={field.onBlur}
            >
              <SelectValue placeholder={placeholder} />
            </SelectTrigger>
            <SelectContent>
              {options.map((option) => (
                <SelectItem key={option.value} value={option.value}>
                  {option.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {description && <FieldDescription>{description}</FieldDescription>}
          {fieldState.invalid && <FieldError errors={[fieldState.error]} />}
        </Field>
      )}
    />
  );
}
