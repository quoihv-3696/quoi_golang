"use client";

import { FileText, X } from "lucide-react";
import { useId, useState } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  acceptAttribute,
  formatLimitMB,
  isAllowedFile,
  type UploadLimits,
  typeListLabel,
  useUploadLimits,
} from "@/lib/upload-limits";

type FileUploadProps = {
  // id của ô chọn tệp để <label htmlFor> trỏ tới; bỏ trống thì tự sinh.
  id?: string;
  value: File[];
  onChange: (files: File[]) => void;
  // Trần số tệp riêng của ô này (vd. phần còn lại của hồ sơ); bỏ trống thì dùng giới hạn từ API.
  maxFiles?: number;
  disabled?: boolean;
  // ref của react-hook-form (field.ref) để setError(..., { shouldFocus: true }) đưa con trỏ vào ô chọn tệp.
  ref?: React.Ref<HTMLInputElement>;
  // Lỗi do form (zod / server) đặt cho ô này: ô được đánh dấu lỗi và aria-describedby trỏ tới errorId, id của phần tử
  // hiển thị lỗi đó (FieldError).
  invalid?: boolean;
  errorId?: string;
};

export function FileUpload({ id, value, onChange, maxFiles, disabled, ref, invalid, errorId }: FileUploadProps) {
  const limits = useUploadLimits();
  const max = maxFiles ?? limits.maxFiles;
  const generatedId = useId();
  const inputId = id ?? generatedId;
  const hintId = `${inputId}-hint`;
  const localErrorId = `${inputId}-error`;
  const [error, setError] = useState<string | null>(null);
  // Đủ số tệp: không đặt disabled lên input (phần tử disabled không nhận focus nên setError(..., { shouldFocus }) của
  // react-hook-form không đưa được con trỏ vào ô lỗi); dùng aria-disabled và chặn mở hộp chọn tệp.
  const full = value.length >= max;

  function handleSelect(event: React.ChangeEvent<HTMLInputElement>) {
    const picked = Array.from(event.target.files ?? []);
    event.target.value = ""; // cho phép chọn lại đúng tệp vừa gỡ
    const problem = validate(picked, value.length, max, limits);
    setError(problem);
    if (!problem) onChange([...value, ...picked]);
  }

  function remove(index: number) {
    setError(null);
    onChange(value.filter((_, i) => i !== index));
  }

  const describedBy = [hintId, error ? localErrorId : null, invalid ? errorId : null].filter(Boolean).join(" ");
  return (
    <div className="flex flex-col gap-2">
      <Input
        id={inputId}
        type="file"
        ref={ref}
        multiple={max - value.length > 1}
        accept={acceptAttribute(limits.allowedTypes)}
        onChange={handleSelect}
        disabled={disabled}
        aria-disabled={full || undefined}
        className={full ? "cursor-not-allowed opacity-50" : undefined}
        onClick={(event) => {
          if (full) event.preventDefault();
        }}
        aria-invalid={Boolean(error) || Boolean(invalid)}
        aria-describedby={describedBy}
      />
      <p id={hintId} className="text-muted-foreground text-xs">
        {typeListLabel(limits.allowedTypes)}; tối đa {max} tệp, mỗi tệp không quá {formatLimitMB(limits.maxFileBytes)}
        MB.
      </p>
      {error && (
        <p id={localErrorId} role="alert" className="text-destructive text-sm">
          {error}
        </p>
      )}
      {value.length > 0 && (
        <ul className="flex flex-col gap-1">
          {value.map((file, index) => (
            <li key={`${file.name}-${index}`} className="flex items-center gap-2 rounded-md border px-2 py-1 text-sm">
              <FileText className="text-muted-foreground size-4 shrink-0" />
              <span className="min-w-0 flex-1 truncate">{file.name}</span>
              <span className="text-muted-foreground shrink-0 text-xs">{formatSize(file.size)}</span>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={`Gỡ ${file.name}`}
                onClick={() => remove(index)}
                disabled={disabled}
              >
                <X />
              </Button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function validate(files: File[], current: number, max: number, limits: UploadLimits): string | null {
  if (current + files.length > max) return `Chỉ được tải lên tối đa ${max} tệp.`;
  const wrongType = files.find((file) => !isAllowedFile(file, limits.allowedTypes));
  if (wrongType) return `Tệp "${wrongType.name}" không phải ${typeListLabel(limits.allowedTypes)}.`;
  const tooLarge = files.find((file) => file.size > limits.maxFileBytes);
  if (tooLarge) return `Tệp "${tooLarge.name}" vượt quá ${formatLimitMB(limits.maxFileBytes)}MB.`;
  return null;
}

export function formatSize(bytes: number): string {
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}
