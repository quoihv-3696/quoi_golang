"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { KeyRound } from "lucide-react";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";
import { z } from "zod";

import { FormInputField } from "@/components/form-fields";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { FieldGroup } from "@/components/ui/field";
import { applyFieldErrors } from "@/components/users/form-errors";
import { PASSWORD_HINT, passwordSchema } from "@/lib/account-password";

const schema = z
  .object({ password: passwordSchema, confirm_password: z.string() })
  .refine((v) => v.password === v.confirm_password, {
    path: ["confirm_password"],
    message: "Nhập lại mật khẩu không khớp",
  });

type Values = z.infer<typeof schema>;

type ResetPasswordDialogProps = {
  name: string;
  // Gọi API cấp lại mật khẩu (PATCH …/password); lỗi ném ra là ApiError có thông báo tiếng Việt.
  onReset: (password: string) => Promise<void>;
};

// Cấp lại mật khẩu cho người dùng: nhập mật khẩu tạm hai lần. Người dùng phải đổi mật khẩu ở lần đăng nhập sau và mọi
// phiên đăng nhập cũ bị thu hồi.
export function ResetPasswordDialog({ name, onReset }: ResetPasswordDialogProps) {
  const [open, setOpen] = useState(false);
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { password: "", confirm_password: "" },
  });

  function handleOpenChange(next: boolean) {
    if (form.formState.isSubmitting) return;
    if (next) form.reset();
    setOpen(next);
  }

  async function submit(values: Values) {
    try {
      await onReset(values.password);
    } catch (err) {
      if (!applyFieldErrors(form, err, ["password"])) {
        toast.error(err instanceof Error ? err.message : "Chưa cấp lại được mật khẩu.");
      }
      return;
    }
    toast.success("Đã cấp lại mật khẩu.", {
      description: "Người dùng phải đổi mật khẩu ở lần đăng nhập tiếp theo; các phiên đăng nhập cũ đã bị thu hồi.",
    });
    setOpen(false);
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogTrigger
        render={
          <Button variant="outline">
            <KeyRound />
            Cấp lại mật khẩu
          </Button>
        }
      />
      <DialogContent>
        <form onSubmit={form.handleSubmit(submit)} noValidate className="grid gap-4">
          <DialogHeader>
            <DialogTitle>Cấp lại mật khẩu cho {name}</DialogTitle>
            <DialogDescription>
              Đặt mật khẩu tạm thời rồi gửi cho người dùng. Họ phải đổi mật khẩu ở lần đăng nhập tiếp theo và mọi phiên
              đăng nhập hiện tại bị đăng xuất.
            </DialogDescription>
          </DialogHeader>
          <FieldGroup>
            <FormInputField
              control={form.control}
              name="password"
              label="Mật khẩu mới"
              description={PASSWORD_HINT}
              type="password"
              autoComplete="new-password"
            />
            <FormInputField
              control={form.control}
              name="confirm_password"
              label="Nhập lại mật khẩu"
              type="password"
              autoComplete="new-password"
            />
          </FieldGroup>
          <DialogFooter>
            <Button type="submit" disabled={form.formState.isSubmitting}>
              {form.formState.isSubmitting ? "Đang lưu…" : "Cấp lại mật khẩu"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
