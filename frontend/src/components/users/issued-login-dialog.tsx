"use client";

import { Check, Copy, Dices } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { generatePassword } from "@/lib/account-password";

// Ô đăng nhập của tài khoản, đúng nhãn trên màn hình đăng nhập: cán bộ dùng "Email", công dân dùng "Số CCCD".
export type LoginId = { label: string; value: string };

// Nút sinh mật khẩu tạm ngẫu nhiên; form tự điền giá trị vào ô mật khẩu và ô nhập lại.
export function GeneratePasswordButton({ onGenerate }: { onGenerate: (password: string) => void }) {
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      className="self-start"
      onClick={() => onGenerate(generatePassword())}
    >
      <Dices />
      Tạo mật khẩu ngẫu nhiên
    </Button>
  );
}

type IssuedLoginBodyProps = {
  title: string;
  login: LoginId;
  password: string;
  // Chỉ có khi vừa tạo tài khoản: backend cũng xếp email thông tin đăng nhập gửi tới địa chỉ này (bất đồng bộ).
  emailTo?: string;
  onDone: () => void;
};

// Nội dung dialog sau khi API đã lưu mật khẩu: hiện thông tin đăng nhập (chỉ một lần) và nút chép cả cụm
// "<nhãn>: … / Mật khẩu: …" để gửi cho người dùng. Clipboard API cần HTTPS hoặc localhost; không chép được thì báo để admin
// tự bôi đen chép (hai ô có select-all).
export function IssuedLoginBody({ title, login, password, emailTo, onDone }: IssuedLoginBodyProps) {
  const [copied, setCopied] = useState(false);

  async function copy() {
    try {
      await navigator.clipboard.writeText(`${login.label}: ${login.value}\nMật khẩu: ${password}`);
      setCopied(true);
    } catch {
      toast.error("Trình duyệt không cho sao chép tự động.", { description: "Hãy bôi đen và chép thủ công." });
    }
  }

  return (
    <>
      <DialogHeader>
        <DialogTitle>{title}</DialogTitle>
        <DialogDescription>
          Gửi thông tin dưới đây cho người dùng — mật khẩu chỉ hiện lần này. Họ phải đổi mật khẩu ở lần đăng nhập tiếp
          theo.
        </DialogDescription>
      </DialogHeader>
      <dl className="bg-muted grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 rounded-lg p-3 text-sm">
        <dt className="text-muted-foreground">{login.label}</dt>
        <dd className="font-mono break-all select-all">{login.value}</dd>
        <dt className="text-muted-foreground">Mật khẩu</dt>
        <dd className="font-mono break-all select-all">{password}</dd>
      </dl>
      {emailTo && <p className="text-muted-foreground text-sm">Thông tin đăng nhập cũng được gửi tới {emailTo}.</p>}
      <DialogFooter>
        <Button type="button" variant="outline" onClick={copy}>
          {copied ? <Check /> : <Copy />}
          {copied ? "Đã sao chép" : "Sao chép thông tin đăng nhập"}
        </Button>
        <Button type="button" onClick={onDone}>
          Xong
        </Button>
      </DialogFooter>
    </>
  );
}

// Dialog hiện ngay sau khi tạo tài khoản; đóng (Xong / Esc / bấm ra ngoài) thì gọi onClose để chuyển sang trang chi tiết.
export function CreatedAccountDialog(props: Omit<IssuedLoginBodyProps, "onDone"> & { onClose: () => void }) {
  const { onClose, ...body } = props;
  return (
    <Dialog open onOpenChange={(next) => !next && onClose()}>
      <DialogContent>
        <IssuedLoginBody {...body} onDone={onClose} />
      </DialogContent>
    </Dialog>
  );
}
