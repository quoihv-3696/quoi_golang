"use client";

import { useState } from "react";
import { toast } from "sonner";

import { FileUpload } from "@/components/file-upload";
import { TextArea } from "@/components/service-types/form-controls";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { type ApplicationDetail, submitSupplement } from "@/lib/citizen-applications";

const NOTE_MAX = 2000;

type Props = {
  code: string;
  onSubmitted: (detail: ApplicationDetail) => void;
  // 409 (hồ sơ không còn yêu cầu bổ sung) hoặc 404: nơi gọi tải lại hồ sơ.
  onStale: () => void;
  onPasswordRequired: () => void;
};

// Form nộp bổ sung: ít nhất 1 tệp (pdf/jpg/png), ghi chú tùy chọn. Lỗi 422 hiện ngay dưới ô tương ứng; 409 thì tải lại
// hồ sơ vì cán bộ / hệ thống đã đổi trạng thái.
export function SupplementForm({ code, onSubmitted, onStale, onPasswordRequired }: Props) {
  const [files, setFiles] = useState<File[]>([]);
  const [note, setNote] = useState("");
  // Đếm theo ký tự Unicode như server (rune): emoji / chữ ngoài BMP tính 1, không phải 2 đơn vị UTF-16.
  const noteLength = Array.from(note).length;
  const [sending, setSending] = useState(false);
  const [errors, setErrors] = useState<{ files?: string; note?: string }>({});

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    if (files.length === 0) return setErrors({ files: "Vui lòng chọn ít nhất một tệp bổ sung." });
    if (noteLength > NOTE_MAX) return setErrors({ note: `Ghi chú tối đa ${NOTE_MAX} ký tự.` });
    setErrors({});
    setSending(true);
    const outcome = await submitSupplement(code, files, note);
    setSending(false);
    if (outcome.ok) {
      toast.success("Đã gửi bổ sung, hồ sơ đang được xử lý tiếp.");
      return onSubmitted(outcome.data);
    }
    switch (outcome.kind) {
      case "password":
        return onPasswordRequired();
      case "conflict":
      case "gone":
        toast.error(outcome.message);
        return onStale();
      case "validation":
        setErrors(outcome.fields);
        return toast.error(
          outcome.fields.files || outcome.fields.note ? "Vui lòng kiểm tra lại các ô báo lỗi." : outcome.message,
        );
      default:
        toast.error(outcome.message);
    }
  }

  return (
    <Card className="border-orange-300 dark:border-orange-800">
      <CardHeader>
        <CardTitle>Nộp bổ sung hồ sơ</CardTitle>
        <CardDescription>
          Cơ quan đang yêu cầu bổ sung. Tải lên giấy tờ theo yêu cầu ở tiến trình bên dưới.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
          <div className="flex flex-col gap-1.5">
            <label htmlFor="supplement-files" className="text-sm font-medium">
              Tệp bổ sung
            </label>
            <FileUpload id="supplement-files" value={files} onChange={setFiles} disabled={sending} />
            {errors.files && <p className="text-destructive text-sm">{errors.files}</p>}
          </div>
          <div className="flex flex-col gap-1.5">
            <label htmlFor="supplement-note" className="text-sm font-medium">
              Ghi chú (không bắt buộc)
            </label>
            <TextArea
              id="supplement-note"
              value={note}
              onChange={(e) => setNote(e.target.value)}
              disabled={sending}
              aria-invalid={Boolean(errors.note) || noteLength > NOTE_MAX}
              className="min-h-24"
            />
            <p className={noteLength > NOTE_MAX ? "text-destructive text-xs" : "text-muted-foreground text-xs"}>
              {noteLength}/{NOTE_MAX}
            </p>
            {errors.note && <p className="text-destructive text-sm">{errors.note}</p>}
          </div>
          <Button type="submit" className="self-start" disabled={sending}>
            {sending ? "Đang gửi..." : "Gửi bổ sung"}
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}
