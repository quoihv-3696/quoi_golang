import { LogIn } from "lucide-react";
import type { Metadata } from "next";
import { Suspense } from "react";

import { CitizenLoginForm } from "@/components/citizen/citizen-login-form";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

export const metadata: Metadata = { title: "Đăng nhập" };

export default function CitizenLoginPage() {
  return (
    <div className="flex flex-1 items-start justify-center sm:items-center">
      <Card className="w-full max-w-sm">
        <CardHeader>
          <span className="bg-primary-soft text-primary-soft-foreground mb-2 flex size-10 items-center justify-center rounded-full">
            <LogIn className="size-5" aria-hidden />
          </span>
          <CardTitle>Đăng nhập</CardTitle>
          <CardDescription>Dùng số CCCD và mật khẩu của tài khoản công dân.</CardDescription>
        </CardHeader>
        <CardContent>
          {/* Form đọc ?next= (useSearchParams) nên cần Suspense khi bật Cache Components. */}
          <Suspense>
            <CitizenLoginForm />
          </Suspense>
        </CardContent>
      </Card>
    </div>
  );
}
