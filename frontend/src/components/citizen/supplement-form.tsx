"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { Controller, useForm, useWatch } from "react-hook-form";
import { toast } from "sonner";
import { z } from "zod";

import { FileUpload } from "@/components/file-upload";
import { TextArea } from "@/components/service-types/form-controls";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { type ApplicationDetail, submitSupplement } from "@/lib/citizen-applications";
import { NOTE_MAX, runeCount } from "@/lib/text-length";

const supplementSchema = z.object({
  files: z.array(z.custom<File>()).min(1, "Vui lòng chọn ít nhất một tệp bổ sung."),
  note: z.string().refine((note) => runeCount(note) <= NOTE_MAX, `Ghi chú tối đa ${NOTE_MAX} ký tự.`),
});

type SupplementValues = z.infer<typeof supplementSchema>;

type Props = {
  code: string;
  onSubmitted: (detail: ApplicationDetail) => void;
  // 409 (hồ sơ không còn yêu cầu bổ sung), 404, lỗi mạng hoặc 5xx: nơi gọi tải lại hồ sơ.
  onStale: () => void;
  onPasswordRequired: () => void;
};

// Form nộp bổ sung: ít nhất 1 tệp (pdf/jpg/png), ghi chú tùy chọn. Lỗi 422 của server gắn vào đúng ô (setError); 409 thì
// tải lại hồ sơ vì cán bộ / hệ thống đã đổi trạng thái; lỗi mạng / 5xx cũng tải lại (có thể bổ sung đã được ghi nhận) nhưng
// giữ tệp và ghi chú đang nhập.
export function SupplementForm({ code, onSubmitted, onStale, onPasswordRequired }: Props) {
  const form = useForm<SupplementValues>({
    resolver: zodResolver(supplementSchema),
    defaultValues: { files: [], note: "" },
  });
  const noteLength = runeCount(useWatch({ control: form.control, name: "note" }));

  async function submit(values: SupplementValues) {
    const outcome = await submitSupplement(code, values.files, values.note);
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
      case "unavailable":
        toast.error(outcome.message, {
          description: "Đang tải lại hồ sơ để kiểm tra; nội dung bạn nhập vẫn được giữ.",
        });
        return onStale();
    }
    // 422 / 413 / lỗi khác: giữ tệp và ghi chú đã nhập, gắn lỗi vào đúng ô, thông báo chung bằng toast.
    const invalid = (["files", "note"] as const).filter((name) => outcome.fields[name]);
    invalid.forEach((name, i) => form.setError(name, { message: outcome.fields[name] }, { shouldFocus: i === 0 }));
    toast.error(
      invalid.length > 0 && outcome.kind === "validation" ? "Vui lòng kiểm tra lại các ô báo lỗi." : outcome.message,
    );
  }

  const sending = form.formState.isSubmitting;
  return (
    <Card className="border-orange-300 dark:border-orange-800">
      <CardHeader>
        <CardTitle>Nộp bổ sung hồ sơ</CardTitle>
        <CardDescription>
          Cơ quan đang yêu cầu bổ sung. Tải lên giấy tờ theo yêu cầu ở tiến trình bên dưới.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <form onSubmit={form.handleSubmit(submit)} noValidate className="flex flex-col gap-4">
          <FieldGroup>
            <Controller
              control={form.control}
              name="files"
              render={({ field, fieldState }) => (
                <Field data-invalid={fieldState.invalid}>
                  <FieldLabel htmlFor="supplement-files">Tệp bổ sung</FieldLabel>
                  <FileUpload
                    id="supplement-files"
                    ref={field.ref}
                    value={field.value}
                    onChange={field.onChange}
                    disabled={sending}
                    invalid={fieldState.invalid}
                    errorId="supplement-files-error"
                  />
                  {fieldState.invalid && <FieldError id="supplement-files-error" errors={[fieldState.error]} />}
                </Field>
              )}
            />
            <Controller
              control={form.control}
              name="note"
              render={({ field, fieldState }) => (
                <Field data-invalid={fieldState.invalid}>
                  <FieldLabel htmlFor="supplement-note">Ghi chú (không bắt buộc)</FieldLabel>
                  <TextArea
                    {...field}
                    id="supplement-note"
                    disabled={sending}
                    aria-invalid={fieldState.invalid || noteLength > NOTE_MAX}
                    className="min-h-24"
                  />
                  <FieldDescription className={noteLength > NOTE_MAX ? "text-destructive" : undefined}>
                    {noteLength}/{NOTE_MAX}
                  </FieldDescription>
                  {fieldState.invalid && <FieldError errors={[fieldState.error]} />}
                </Field>
              )}
            />
          </FieldGroup>
          <Button type="submit" className="self-start" disabled={sending}>
            {sending ? "Đang gửi..." : "Gửi bổ sung"}
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}
