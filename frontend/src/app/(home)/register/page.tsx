import { UserPlus } from "lucide-react";
import type { Metadata } from "next";
import { Suspense } from "react";

import { CitizenRegisterForm } from "@/components/citizen/citizen-register-form";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

export const metadata: Metadata = { title: "Đăng ký" };

export default function CitizenRegisterPage() {
  return (
    <div className="flex flex-1 justify-center">
      <Card className="w-full max-w-2xl">
        <CardHeader>
          <span className="bg-primary-soft text-primary-soft-foreground mb-2 flex size-10 items-center justify-center rounded-full">
            <UserPlus className="size-5" aria-hidden />
          </span>
          <CardTitle>Đăng ký tài khoản công dân</CardTitle>
          <CardDescription>Mỗi người một tài khoản: số CCCD, email và số điện thoại không được trùng.</CardDescription>
        </CardHeader>
        <CardContent>
          {/* Form đọc ?next= (useSearchParams) nên cần Suspense khi bật Cache Components. */}
          <Suspense>
            <CitizenRegisterForm />
          </Suspense>
        </CardContent>
      </Card>
    </div>
  );
}
