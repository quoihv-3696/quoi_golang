"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { TriangleAlert } from "lucide-react";
import { Controller, useForm, useWatch } from "react-hook-form";
import { z } from "zod";

import { useApplicationActionResult } from "@/components/applications/actions/use-application-action-result";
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
import {
  approveApplication,
  rejectApplication,
  requestSupplement,
  returnApplicationResult,
} from "@/lib/admin-application-actions";
import type { AdminApplicationDetail } from "@/lib/admin-applications";
import { goTrimSpace, NOTE_MAX, runeCount } from "@/lib/text-length";

export type NoteAction = "request_supplement" | "reject" | "approve" | "return_result";

type Config = {
  title: string;
  description: string;
  label: string;
  required: boolean;
  submit: string;
  success: string;
  destructive?: boolean;
  warning?: string;
  // Tên trường lỗi 422 của API cho ô ghi chú.
  apiField: "note" | "reason";
  schema: typeof optionalSchema;
  call: (id: number, text: string) => Promise<AdminApplicationDetail>;
};

const textSchema = (required: boolean, message: string) =>
  z.object({
    text: z
      .string()
      .refine((text) => !required || goTrimSpace(text) !== "", message)
      .refine((text) => runeCount(text) <= NOTE_MAX, `Tối đa ${NOTE_MAX} ký tự.`),
  });
const optionalSchema = textSchema(false, "");
type Values = z.infer<typeof optionalSchema>;

const CONFIG: Record<NoteAction, Config> = {
  request_supplement: {
    title: "Yêu cầu bổ sung",
    description: "Công dân sẽ nhận thông báo và nộp thêm giấy tờ theo yêu cầu bên dưới.",
    label: "Nội dung yêu cầu bổ sung",
    required: true,
    submit: "Gửi yêu cầu",
    success: "Đã gửi yêu cầu bổ sung cho công dân.",
    apiField: "note",
    schema: textSchema(true, "Vui lòng nhập nội dung yêu cầu bổ sung."),
    call: requestSupplement,
  },
  reject: {
    title: "Từ chối hồ sơ",
    description:
      "Công dân sẽ thấy lý do từ chối. Tải tài liệu phản hồi (nếu có) trước khi từ chối: sau khi quyết định, hồ sơ sẽ tự trả kết quả cho công dân.",
    label: "Lý do từ chối",
    required: true,
    submit: "Từ chối hồ sơ",
    success: "Đã từ chối hồ sơ.",
    destructive: true,
    apiField: "reason",
    schema: textSchema(true, "Vui lòng nhập lý do từ chối."),
    call: rejectApplication,
  },
  approve: {
    title: "Duyệt hồ sơ",
    description:
      "Hồ sơ được ghi nhận là đã duyệt. Tải tài liệu phản hồi (nếu có) trước khi duyệt: sau khi quyết định, hồ sơ sẽ tự trả kết quả cho công dân.",
    label: "Ghi chú kết quả (không bắt buộc)",
    required: false,
    submit: "Duyệt hồ sơ",
    success: "Đã duyệt hồ sơ.",
    apiField: "note",
    schema: optionalSchema,
    call: approveApplication,
  },
  return_result: {
    title: "Trả kết quả",
    description: "Công dân sẽ nhận kết quả xử lý hồ sơ.",
    label: "Ghi chú gửi công dân (không bắt buộc)",
    required: false,
    submit: "Trả kết quả",
    success: "Đã trả kết quả, hồ sơ được đóng.",
    warning: "Hồ sơ sẽ được đóng và không thể thao tác thêm sau khi trả kết quả.",
    apiField: "note",
    schema: optionalSchema,
    call: returnApplicationResult,
  },
};

type Props = { action: NoteAction; id: number; open: boolean; onOpenChange: (open: boolean) => void };

// Một dialog cho bốn thao tác chỉ cần một ô văn bản (yêu cầu bổ sung, từ chối, duyệt, trả kết quả).
export function NoteActionDialog({ action, id, open, onOpenChange }: Props) {
  const cfg = CONFIG[action];
  const { succeed, fail } = useApplicationActionResult(id);
  const form = useForm<Values>({ resolver: zodResolver(cfg.schema), defaultValues: { text: "" } });
  const length = runeCount(useWatch({ control: form.control, name: "text" }));
  const sending = form.formState.isSubmitting;

  async function submit(values: Values) {
    try {
      succeed(await cfg.call(id, values.text), cfg.success);
      onOpenChange(false);
    } catch (err) {
      if (fail(err, form, { [cfg.apiField]: "text" })) onOpenChange(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !sending && onOpenChange(next)}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{cfg.title}</DialogTitle>
          <DialogDescription>{cfg.description}</DialogDescription>
        </DialogHeader>
        <form onSubmit={form.handleSubmit(submit)} noValidate className="flex flex-col gap-4">
          {cfg.warning && (
            <p role="alert" className="text-destructive flex items-start gap-2 text-sm font-medium">
              <TriangleAlert className="mt-0.5 size-4 shrink-0" />
              {cfg.warning}
            </p>
          )}
          <Controller
            control={form.control}
            name="text"
            render={({ field, fieldState }) => (
              <Field data-invalid={fieldState.invalid}>
                <FieldLabel htmlFor={`${action}-text`}>{cfg.label}</FieldLabel>
                <TextArea
                  {...field}
                  id={`${action}-text`}
                  disabled={sending}
                  aria-invalid={fieldState.invalid}
                  className="min-h-24"
                />
                <FieldDescription className={length > NOTE_MAX ? "text-destructive" : undefined}>
                  {length}/{NOTE_MAX}
                </FieldDescription>
                {fieldState.invalid && <FieldError errors={[fieldState.error]} />}
              </Field>
            )}
          />
          <DialogFooter>
            <Button type="button" variant="outline" disabled={sending} onClick={() => onOpenChange(false)}>
              Hủy
            </Button>
            <Button type="submit" variant={cfg.destructive ? "destructive" : "default"} disabled={sending}>
              {sending ? "Đang xử lý..." : cfg.submit}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
