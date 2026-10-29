"use client";

import { type FieldRow } from "@/components/service-types/form-fields-model";
import { TextArea, Toggle } from "@/components/service-types/form-controls";
import { Input } from "@/components/ui/input";

type ConstraintsProps = {
  row: FieldRow;
  index: number;
  errors: Record<string, string>;
  disabled: boolean;
  onChange: (patch: Partial<FieldRow>) => void;
};

function Err({ message }: { message?: string }) {
  return message ? (
    <p role="alert" className="text-destructive text-xs">
      {message}
    </p>
  ) : null;
}

// Ô ràng buộc chỉ hiện ô nhập hợp lệ với loại đang chọn (khớp quy tắc formschema ở backend).
export function FormFieldConstraints({ row, index, errors, disabled, onChange }: ConstraintsProps) {
  const n = index + 1;
  switch (row.type) {
    case "select":
      return (
        <div className="flex flex-col gap-1">
          <TextArea
            aria-label={`Các lựa chọn của trường ${n} (mỗi dòng một lựa chọn)`}
            placeholder="Mỗi dòng một lựa chọn"
            rows={3}
            value={row.optionsText}
            disabled={disabled}
            aria-invalid={Boolean(errors.options)}
            onChange={(e) => onChange({ optionsText: e.target.value })}
          />
          <Err message={errors.options} />
        </div>
      );
    case "text":
    case "textarea":
      return (
        <div className="flex flex-col gap-1">
          <Input
            type="number"
            min={1}
            max={5000}
            placeholder="Độ dài tối đa"
            aria-label={`Độ dài tối đa của trường ${n}`}
            value={row.maxLength}
            disabled={disabled}
            aria-invalid={Boolean(errors.max_length)}
            onChange={(e) => onChange({ maxLength: e.target.value })}
          />
          <Err message={errors.max_length} />
        </div>
      );
    case "number":
      return (
        <div className="flex flex-col gap-1">
          <div className="flex gap-2">
            <Input
              type="number"
              placeholder="Nhỏ nhất"
              aria-label={`Giá trị nhỏ nhất của trường ${n}`}
              value={row.min}
              disabled={disabled}
              aria-invalid={Boolean(errors.min)}
              onChange={(e) => onChange({ min: e.target.value })}
            />
            <Input
              type="number"
              placeholder="Lớn nhất"
              aria-label={`Giá trị lớn nhất của trường ${n}`}
              value={row.max}
              disabled={disabled}
              aria-invalid={Boolean(errors.max)}
              onChange={(e) => onChange({ max: e.target.value })}
            />
          </div>
          <Err message={errors.min} />
          <Err message={errors.max} />
        </div>
      );
    case "file":
      return (
        <div className="flex flex-col gap-1">
          <label className="flex items-center gap-2 text-sm">
            <Toggle checked={row.multiple} disabled={disabled} onCheckedChange={(multiple) => onChange({ multiple })} />
            Cho phép nhiều tệp
          </label>
          <Err message={errors.multiple} />
        </div>
      );
    default:
      return <span className="text-muted-foreground text-sm">—</span>;
  }
}
