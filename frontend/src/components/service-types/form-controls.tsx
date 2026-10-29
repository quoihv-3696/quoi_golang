"use client";

import { Controller, type Control, type FieldPath, type FieldValues } from "react-hook-form";

import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import { cn } from "@/lib/utils";

// Chưa có Textarea / Switch trong components/ui nên dùng thẻ gốc, cùng kiểu viền với Input.
export function TextArea({ className, ...props }: React.ComponentProps<"textarea">) {
  return (
    <textarea
      className={cn(
        "border-input placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-ring/50 aria-invalid:border-destructive aria-invalid:ring-destructive/20 dark:bg-input/30 min-h-16 w-full rounded-lg border bg-transparent px-2.5 py-1.5 text-base outline-none focus-visible:ring-3 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:ring-3 md:text-sm",
        className,
      )}
      {...props}
    />
  );
}

type ToggleProps = Omit<React.ComponentProps<"input">, "type" | "onChange"> & {
  onCheckedChange: (checked: boolean) => void;
  // "switch" cho công tắc bật / tắt, "checkbox" cho ô đánh dấu.
  kind?: "switch" | "checkbox";
};

export function Toggle({ onCheckedChange, kind = "checkbox", className, ...props }: ToggleProps) {
  return (
    <input
      type="checkbox"
      role={kind === "switch" ? "switch" : undefined}
      onChange={(event) => onCheckedChange(event.target.checked)}
      className={cn("accent-primary size-4 cursor-pointer disabled:cursor-not-allowed disabled:opacity-50", className)}
      {...props}
    />
  );
}

type BaseProps<T extends FieldValues> = { control: Control<T>; name: FieldPath<T>; label: string; disabled?: boolean };

export function FormTextareaField<T extends FieldValues>({ control, name, label, disabled }: BaseProps<T>) {
  return (
    <Controller
      control={control}
      name={name}
      disabled={disabled}
      render={({ field, fieldState }) => (
        <Field data-invalid={fieldState.invalid}>
          <FieldLabel htmlFor={field.name}>{label}</FieldLabel>
          <TextArea {...field} id={field.name} value={field.value ?? ""} aria-invalid={fieldState.invalid} />
          {fieldState.invalid && <FieldError errors={[fieldState.error]} />}
        </Field>
      )}
    />
  );
}

export function FormSwitchField<T extends FieldValues>({ control, name, label, disabled }: BaseProps<T>) {
  return (
    <Controller
      control={control}
      name={name}
      disabled={disabled}
      render={({ field }) => (
        <Field orientation="horizontal">
          <Toggle
            kind="switch"
            id={field.name}
            checked={Boolean(field.value)}
            disabled={field.disabled}
            onCheckedChange={field.onChange}
          />
          <FieldLabel htmlFor={field.name}>{label}</FieldLabel>
        </Field>
      )}
    />
  );
}
