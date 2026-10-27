"use client";

import { FileText, X } from "lucide-react";
import { useId, useState } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

// Khớp giới hạn của backend: chỉ pdf/jpeg/png (storage), tối đa 5 tệp mỗi request (server.MaxFilesPerRequest),
// mỗi tệp tối đa MAX_UPLOAD_MB (mặc định 10MB). Backend vẫn kiểm lại theo nội dung tệp.
const ACCEPTED_TYPES = ["application/pdf", "image/jpeg", "image/png"];
const DEFAULT_MAX_FILES = 5;
const DEFAULT_MAX_SIZE_MB = 10;

type FileUploadProps = {
  value: File[];
  onChange: (files: File[]) => void;
  maxFiles?: number;
  maxSizeMB?: number;
  disabled?: boolean;
};

export function FileUpload({
  value,
  onChange,
  maxFiles = DEFAULT_MAX_FILES,
  maxSizeMB = DEFAULT_MAX_SIZE_MB,
  disabled,
}: FileUploadProps) {
  const inputId = useId();
  const [error, setError] = useState<string | null>(null);

  function handleSelect(event: React.ChangeEvent<HTMLInputElement>) {
    const picked = Array.from(event.target.files ?? []);
    event.target.value = ""; // cho phép chọn lại đúng tệp vừa gỡ
    const problem = validate(picked, value.length, maxFiles, maxSizeMB);
    setError(problem);
    if (!problem) onChange([...value, ...picked]);
  }

  function remove(index: number) {
    setError(null);
    onChange(value.filter((_, i) => i !== index));
  }

  return (
    <div className="flex flex-col gap-2">
      <Input
        id={inputId}
        type="file"
        multiple
        accept={ACCEPTED_TYPES.join(",")}
        onChange={handleSelect}
        disabled={disabled || value.length >= maxFiles}
        aria-invalid={Boolean(error)}
      />
      <p className="text-muted-foreground text-xs">
        PDF, JPG hoặc PNG; tối đa {maxFiles} tệp, mỗi tệp không quá {maxSizeMB}MB.
      </p>
      {error && <p className="text-destructive text-sm">{error}</p>}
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

function validate(files: File[], current: number, maxFiles: number, maxSizeMB: number): string | null {
  if (current + files.length > maxFiles) return `Chỉ được tải lên tối đa ${maxFiles} tệp.`;
  const wrongType = files.find((file) => !isAccepted(file));
  if (wrongType) return `Tệp "${wrongType.name}" không phải PDF, JPG hoặc PNG.`;
  const tooLarge = files.find((file) => file.size > maxSizeMB * 1024 * 1024);
  if (tooLarge) return `Tệp "${tooLarge.name}" vượt quá ${maxSizeMB}MB.`;
  return null;
}

// Một số trình duyệt / hệ điều hành báo file.type rỗng cho PDF hợp lệ: khi đó xét theo đuôi tệp.
function isAccepted(file: File): boolean {
  if (file.type) return ACCEPTED_TYPES.includes(file.type);
  return /\.(pdf|jpe?g|png)$/i.test(file.name);
}

function formatSize(bytes: number): string {
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}
