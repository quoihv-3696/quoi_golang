"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { Controller, useForm, useWatch } from "react-hook-form";
import { z } from "zod";

import { useApplicationActionResult } from "@/components/applications/actions/use-application-action-result";
import { FileUpload } from "@/components/file-upload";
import { TextArea } from "@/components/service-types/form-controls";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Field, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field";
import { uploadResponseDocuments } from "@/lib/admin-application-actions";
import { NOTE_MAX, runeCount } from "@/lib/text-length";

const uploadSchema = z.object({
  files: z.array(z.custom<File>()).min(1, "Vui lòng chọn ít nhất một tệp."),
  note: z.string().refine((note) => runeCount(note) <= NOTE_MAX, `Ghi chú tối đa ${NOTE_MAX} ký tự.`),
});
type UploadValues = z.infer<typeof uploadSchema>;

type Props = { id: number; open: boolean; onOpenChange: (open: boolean) => void };

// Tải tài liệu phản hồi cho công dân: nhiều tệp (số tệp và kiểu tệp theo giới hạn của hệ thống) + ghi chú tùy chọn; công dân xem và tải được ngay.
export function ResponseUploadDialog({ id, open, onOpenChange }: Props) {
  const { succeed, fail } = useApplicationActionResult(id);
  const form = useForm<UploadValues>({ resolver: zodResolver(uploadSchema), defaultValues: { files: [], note: "" } });
  const noteLength = runeCount(useWatch({ control: form.control, name: "note" }));
  const sending = form.formState.isSubmitting;

  async function submit(values: UploadValues) {
    try {
      succeed(await uploadResponseDocuments(id, values.files, values.note), "Đã tải tài liệu phản hồi cho công dân.");
      onOpenChange(false);
    } catch (err) {
      if (fail(err, form, { files: "files", note: "note" })) onOpenChange(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !sending && onOpenChange(next)}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Tải tài liệu phản hồi</DialogTitle>
          <DialogDescription>Công dân xem và tải được các tệp này ngay trong hồ sơ của mình.</DialogDescription>
        </DialogHeader>
        <form onSubmit={form.handleSubmit(submit)} noValidate className="flex flex-col gap-4">
          <Controller
            control={form.control}
            name="files"
            render={({ field, fieldState }) => (
              <Field data-invalid={fieldState.invalid}>
                <FieldLabel htmlFor="response-files">Tệp tài liệu</FieldLabel>
                <FileUpload
                  id="response-files"
                  ref={field.ref}
                  value={field.value}
                  onChange={field.onChange}
                  disabled={sending}
                  invalid={fieldState.invalid}
                  errorId="response-files-error"
                />
                {fieldState.invalid && <FieldError id="response-files-error" errors={[fieldState.error]} />}
              </Field>
            )}
          />
          <Controller
            control={form.control}
            name="note"
            render={({ field, fieldState }) => (
              <Field data-invalid={fieldState.invalid}>
                <FieldLabel htmlFor="response-note">Ghi chú gửi công dân (không bắt buộc)</FieldLabel>
                <TextArea
                  {...field}
                  id="response-note"
                  disabled={sending}
                  aria-invalid={fieldState.invalid}
                  className="min-h-20"
                />
                <FieldDescription className={noteLength > NOTE_MAX ? "text-destructive" : undefined}>
                  {noteLength}/{NOTE_MAX}
                </FieldDescription>
                {fieldState.invalid && <FieldError errors={[fieldState.error]} />}
              </Field>
            )}
          />
          <DialogFooter>
            <Button type="button" variant="outline" disabled={sending} onClick={() => onOpenChange(false)}>
              Hủy
            </Button>
            <Button type="submit" disabled={sending}>
              {sending ? "Đang tải lên..." : "Tải lên"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
