"use client";

import { zodResolver } from "@hookform/resolvers/zod";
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
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { forwardApplication, type ForwardRecipient, useForwardRecipients } from "@/lib/admin-application-actions";
import { NOTE_MAX, runeCount } from "@/lib/text-length";

const forwardSchema = z.object({
  recipient: z.string().min(1, "Vui lòng chọn người nhận."),
  message: z.string().refine((text) => runeCount(text) <= NOTE_MAX, `Tin nhắn tối đa ${NOTE_MAX} ký tự.`),
});
type ForwardValues = z.infer<typeof forwardSchema>;

const label = (r: ForwardRecipient) => `${r.full_name}${r.role === "manager" ? " (Trưởng phòng)" : ""}`;

// Danh sách API đã xếp theo phòng; nhóm theo id phòng (tên phòng có thể trùng), bỏ người đang giữ hồ sơ.
function groupByDepartment(recipients: ForwardRecipient[], assigneeId?: number) {
  const groups = new Map<string, { id: string; name: string; items: ForwardRecipient[] }>();
  for (const r of recipients) {
    if (r.id === assigneeId) continue;
    const key = String(r.department?.id ?? "");
    const group = groups.get(key) ?? { id: key, name: r.department?.name ?? "", items: [] };
    group.items.push(r);
    groups.set(key, group);
  }
  return [...groups.values()];
}

type Props = { id: number; assigneeId?: number; open: boolean; onOpenChange: (open: boolean) => void };

// Chuyển hồ sơ cho cán bộ khác: người nhận (theo phòng) + tin nhắn nội bộ tùy chọn (công dân không thấy).
export function ForwardDialog({ id, assigneeId, open, onOpenChange }: Props) {
  const { succeed, fail } = useApplicationActionResult(id);
  const recipients = useForwardRecipients(open);
  const form = useForm<ForwardValues>({
    resolver: zodResolver(forwardSchema),
    defaultValues: { recipient: "", message: "" },
  });
  const length = runeCount(useWatch({ control: form.control, name: "message" }));
  const sending = form.formState.isSubmitting;
  const groups = groupByDepartment(recipients.data ?? [], assigneeId);
  const items = groups.flatMap((g) => g.items).map((r) => ({ value: String(r.id), label: label(r) }));

  async function submit(values: ForwardValues) {
    try {
      succeed(await forwardApplication(id, Number(values.recipient), values.message), "Đã chuyển hồ sơ.");
      onOpenChange(false);
    } catch (err) {
      if (fail(err, form, { to_staff_account_id: "recipient", message: "message" })) onOpenChange(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !sending && onOpenChange(next)}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Chuyển hồ sơ</DialogTitle>
          <DialogDescription>Người nhận sẽ thấy hồ sơ là hồ sơ mới và trở thành người đang giữ.</DialogDescription>
        </DialogHeader>
        <form onSubmit={form.handleSubmit(submit)} noValidate className="flex flex-col gap-4">
          <Controller
            control={form.control}
            name="recipient"
            render={({ field, fieldState }) => (
              <Field data-invalid={fieldState.invalid}>
                <FieldLabel htmlFor="forward-recipient">Người nhận</FieldLabel>
                <Select
                  items={items}
                  name={field.name}
                  value={field.value || null}
                  onValueChange={(value) => field.onChange(value ?? "")}
                  disabled={sending || recipients.isLoading}
                >
                  <SelectTrigger id="forward-recipient" className="w-full" aria-invalid={fieldState.invalid}>
                    <SelectValue placeholder={recipients.isLoading ? "Đang tải..." : "Chọn người nhận"} />
                  </SelectTrigger>
                  <SelectContent>
                    {groups.map((group) => (
                      <SelectGroup key={group.id}>
                        <SelectLabel>{group.name}</SelectLabel>
                        {group.items.map((r) => (
                          <SelectItem key={r.id} value={String(r.id)}>
                            {label(r)}
                          </SelectItem>
                        ))}
                      </SelectGroup>
                    ))}
                  </SelectContent>
                </Select>
                {recipients.isError && (
                  <p role="alert" className="text-destructive text-sm">
                    {recipients.error.message}{" "}
                    <Button
                      type="button"
                      variant="link"
                      size="sm"
                      className="px-1"
                      onClick={() => void recipients.refetch()}
                    >
                      Thử lại
                    </Button>
                  </p>
                )}
                {fieldState.invalid && <FieldError errors={[fieldState.error]} />}
              </Field>
            )}
          />
          <Controller
            control={form.control}
            name="message"
            render={({ field, fieldState }) => (
              <Field data-invalid={fieldState.invalid}>
                <FieldLabel htmlFor="forward-message">Tin nhắn nội bộ (không bắt buộc)</FieldLabel>
                <TextArea
                  {...field}
                  id="forward-message"
                  disabled={sending}
                  aria-invalid={fieldState.invalid}
                  className="min-h-20"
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
            <Button type="submit" disabled={sending || recipients.isLoading}>
              {sending ? "Đang chuyển..." : "Chuyển hồ sơ"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
