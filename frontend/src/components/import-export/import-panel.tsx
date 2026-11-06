"use client";

import { useQueryClient } from "@tanstack/react-query";
import { FileDown, Loader2, Upload } from "lucide-react";
import { useId, useRef, useState } from "react";
import { toast } from "sonner";

import { ImportErrorTable } from "@/components/import-export/import-error-table";
import { useCsvDownload } from "@/components/import-export/use-csv-download";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { CURRENT_ADMIN_QUERY_KEY } from "@/hooks/use-current-admin";
import { formatSize } from "@/components/file-upload";
import { importTemplatePath } from "@/lib/csv-download";
import {
  IMPORT_ENTITIES,
  IMPORT_MAX_MB,
  type ImportEntity,
  ImportError,
  importCsv,
  importEntityInfo,
  type ImportRowError,
  validateImportFile,
} from "@/lib/csv-import";

type RowFailure = { message: string; rows: ImportRowError[] };

const ENTITY_ITEMS = IMPORT_ENTITIES.map((e) => ({ value: e.entity, label: e.label }));

// Tab Import (chỉ super admin): chọn loại → tải file mẫu → chọn .csv → import; lỗi từng dòng hiện thành bảng.
export function ImportPanel() {
  const queryClient = useQueryClient();
  const { pending: downloading, run: download } = useCsvDownload();
  const fileId = useId();
  const input = useRef<HTMLInputElement>(null);
  const [entity, setEntity] = useState<ImportEntity>("departments");
  const [file, setFile] = useState<File | null>(null);
  const [fileError, setFileError] = useState<string | null>(null);
  const [failure, setFailure] = useState<RowFailure | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const info = importEntityInfo(entity);

  function resetFile() {
    setFile(null);
    if (input.current) input.current.value = "";
  }

  function changeEntity(next: ImportEntity) {
    setEntity(next);
    setFailure(null);
    setFileError(null);
  }

  function changeFile(event: React.ChangeEvent<HTMLInputElement>) {
    const picked = event.target.files?.[0] ?? null;
    setFailure(null);
    const problem = picked ? validateImportFile(picked) : null;
    setFileError(problem);
    if (problem) resetFile();
    else setFile(picked);
  }

  async function submit() {
    if (!file || submitting) return;
    setSubmitting(true);
    setFailure(null);
    setFileError(null);
    try {
      const imported = await importCsv(entity, file);
      toast.success(`Đã import ${imported} ${info.label.toLowerCase()}.`);
      resetFile();
      await Promise.all(info.queryKeys.map((queryKey) => queryClient.invalidateQueries({ queryKey })));
    } catch (err) {
      handleError(err);
    } finally {
      setSubmitting(false);
    }
  }

  function handleError(err: unknown) {
    if (!(err instanceof Error)) return toast.error("Chưa import được, vui lòng thử lại.");
    if (!(err instanceof ImportError)) return toast.error(err.message);
    if (err.status === 401) void queryClient.invalidateQueries({ queryKey: CURRENT_ADMIN_QUERY_KEY });
    // Lỗi nội dung tệp: người dùng sẽ sửa tệp rồi import lại. Bỏ tệp đang chọn để họ chọn lại bản đã sửa — gửi lại File
    // cũ sau khi tệp trên đĩa đã đổi thì trình duyệt chặn upload (Chrome: ERR_UPLOAD_FILE_CHANGED).
    if (err.status === 422) resetFile();
    if (err.status === 422 && err.rows.length > 0) return setFailure({ message: err.message, rows: err.rows });
    if (err.status === 422 && err.fields.file) return setFileError(err.fields.file);
    toast.error(err.message);
  }

  return (
    <div className="flex max-w-2xl flex-col gap-5">
      <div className="flex flex-col gap-2">
        <Label htmlFor={`${fileId}-entity`}>Loại dữ liệu</Label>
        <Select items={ENTITY_ITEMS} value={entity} onValueChange={(v) => changeEntity(v as ImportEntity)}>
          <SelectTrigger id={`${fileId}-entity`} className="w-full sm:w-64" disabled={submitting}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {ENTITY_ITEMS.map((item) => (
              <SelectItem key={item.value} value={item.value}>
                {item.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <p className="text-muted-foreground text-xs">
          {info.hint} Thứ tự nên import: phòng ban, cán bộ; lĩnh vực dịch vụ phải có sẵn.
        </p>
      </div>

      <Button
        variant="outline"
        className="w-full sm:w-fit"
        disabled={downloading !== null}
        onClick={() => download("template", importTemplatePath(entity), "", `${entity}-template.csv`)}
      >
        {downloading ? <Loader2 className="animate-spin" /> : <FileDown />}
        Tải file mẫu
      </Button>

      <div className="flex flex-col gap-2">
        <Label htmlFor={fileId}>Tệp CSV</Label>
        <Input
          ref={input}
          id={fileId}
          type="file"
          accept=".csv,text/csv"
          onChange={changeFile}
          disabled={submitting}
          aria-invalid={Boolean(fileError)}
          aria-describedby={fileError ? `${fileId}-error` : undefined}
        />
        <p className="text-muted-foreground text-xs">Chỉ nhận tệp .csv UTF-8, tối đa {IMPORT_MAX_MB}MB.</p>
        {file && (
          <p className="text-sm">
            {file.name} <span className="text-muted-foreground text-xs">({formatSize(file.size)})</span>
          </p>
        )}
        {fileError && (
          <p id={`${fileId}-error`} className="text-destructive text-sm">
            {fileError}
          </p>
        )}
      </div>

      <Button className="w-full sm:w-fit" disabled={!file || submitting} onClick={submit}>
        {submitting ? <Loader2 className="animate-spin" /> : <Upload />}
        {submitting ? "Đang import…" : "Import"}
      </Button>

      {failure && <ImportErrorTable message={failure.message} rows={failure.rows} />}
    </div>
  );
}
