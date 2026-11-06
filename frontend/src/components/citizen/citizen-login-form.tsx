"use client";

import Link from "next/link";

import { CitizenCredentialsForm } from "@/components/citizen/citizen-credentials-form";
import { LockedNotice } from "@/components/locked-notice";
import { useSignedInRedirect } from "@/hooks/use-signed-in-redirect";
import { CITIZEN_REGISTER } from "@/lib/citizen-paths";

// Form đăng nhập công dân bằng số CCCD. Đăng nhập xong useSignedInRedirect chuyển về ?next= (mặc định trang chủ).
export function CitizenLoginForm() {
  const nextQuery = useSignedInRedirect();
  return (
    <>
      <LockedNotice />
      <CitizenCredentialsForm>
        <p className="text-muted-foreground text-center text-sm">
          Chưa có tài khoản?{" "}
          <Link href={`${CITIZEN_REGISTER}${nextQuery}`} className="text-foreground underline underline-offset-4">
            Đăng ký
          </Link>
        </p>
      </CitizenCredentialsForm>
    </>
  );
}
