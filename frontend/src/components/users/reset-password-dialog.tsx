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
import { GeneratePasswordButton, IssuedLoginBody, type LoginId } from "@/components/users/issued-login-dialog";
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
  // Ô đăng nhập của tài khoản, đưa vào cụm thông tin admin sao chép gửi người dùng.
  login: LoginId;
  // Gọi API cấp lại mật khẩu (PATCH …/password); lỗi ném ra là ApiError có thông báo tiếng Việt.
  onReset: (password: string) => Promise<void>;
};

// Cấp lại mật khẩu cho người dùng: nhập mật khẩu tạm hai lần hoặc bấm tạo ngẫu nhiên. Lưu xong, dialog chuyển sang màn
// thông tin đăng nhập để admin sao chép gửi đi. Người dùng phải đổi mật khẩu ở lần đăng nhập sau và mọi phiên cũ bị thu hồi.
export function ResetPasswordDialog({ name, login, onReset }: ResetPasswordDialogProps) {
  const [open, setOpen] = useState(false);
  // Mật khẩu đã được API lưu (null = đang ở bước nhập).
  const [issued, setIssued] = useState<string | null>(null);
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { password: "", confirm_password: "" },
  });

  function handleOpenChange(next: boolean) {
    if (form.formState.isSubmitting) return;
    if (next) {
      form.reset();
      setIssued(null);
    }
    setOpen(next);
  }

  function fillGenerated(password: string) {
    form.setValue("password", password, { shouldValidate: true });
    form.setValue("confirm_password", password, { shouldValidate: true });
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
    toast.success("Đã cấp lại mật khẩu.", { description: "Các phiên đăng nhập cũ của người dùng đã bị thu hồi." });
    setIssued(values.password);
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
        {issued !== null ? (
          <IssuedLoginBody
            title={`Đã cấp lại mật khẩu cho ${name}`}
            login={login}
            password={issued}
            onDone={() => setOpen(false)}
          />
        ) : (
          <form onSubmit={form.handleSubmit(submit)} noValidate className="grid gap-4">
            <DialogHeader>
              <DialogTitle>Cấp lại mật khẩu cho {name}</DialogTitle>
              <DialogDescription>
                Đặt mật khẩu tạm thời rồi gửi cho người dùng. Họ phải đổi mật khẩu ở lần đăng nhập tiếp theo và mọi
                phiên đăng nhập hiện tại bị đăng xuất.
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
              <GeneratePasswordButton onGenerate={fillGenerated} />
            </FieldGroup>
            <DialogFooter>
              <Button type="submit" disabled={form.formState.isSubmitting}>
                {form.formState.isSubmitting ? "Đang lưu…" : "Cấp lại mật khẩu"}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
