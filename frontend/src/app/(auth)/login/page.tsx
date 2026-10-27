"use client";

import { toast } from "sonner";

import { LoginForm } from "@/components/login-form";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

// Phase 05 thay bằng POST /api/admin/auth/login rồi chuyển tới trang trước đó (?next=)
// hoặc /change-password khi must_change_password = true.
async function submitLogin() {
  toast.info("Đăng nhập sẽ hoạt động khi có API xác thực cán bộ.");
}

export default function LoginPage() {
  return (
    <main className="bg-muted flex min-h-svh items-center justify-center p-4">
      <Card className="w-full max-w-sm">
        <CardHeader>
          <CardTitle>Dịch vụ công – Quản trị</CardTitle>
          <CardDescription>Đăng nhập bằng email cán bộ được cấp.</CardDescription>
        </CardHeader>
        <CardContent>
          <LoginForm onSubmit={submitLogin} />
        </CardContent>
      </Card>
    </main>
  );
}
