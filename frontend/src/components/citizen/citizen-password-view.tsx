"use client";

import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";

import { ChangePasswordForm, type ChangePasswordValues } from "@/components/change-password-form";
import { LoadError } from "@/components/citizen/load-error";
import { Button, buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { CURRENT_CITIZEN_QUERY_KEY } from "@/hooks/use-current-citizen";
import { useRequireCitizen } from "@/hooks/use-require-citizen";
import { type CurrentCitizen, logoutCitizen } from "@/lib/citizen-auth";
import { CITIZEN_PASSWORD, CITIZEN_PROFILE } from "@/lib/citizen-paths";
import { changeCitizenPassword } from "@/lib/citizen-profile";
import { emitCitizenSession } from "@/lib/citizen-session";
import { safeNextPath } from "@/lib/safe-next-path";

// Trang đổi mật khẩu công dân; tài khoản mới cấp / vừa được cán bộ cấp lại mật khẩu bị dẫn tới đây (must_change_password).
export function CitizenPasswordView() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const { citizen, guest, error, refetch } = useRequireCitizen(CITIZEN_PASSWORD, { keepOnSessionExpired: true });

  async function submit(values: ChangePasswordValues) {
    const result = await changeCitizenPassword({
      current_password: values.current_password,
      new_password: values.new_password,
    });
    if (!result.ok) {
      // Có lỗi theo ô (422) thì form hiện ngay tại ô; còn lại (429, mạng, 5xx) báo bằng toast.
      if (Object.keys(result.fields).length === 0) toast.error(result.message);
      return result.fields;
    }
    // API đã thay cookie bằng token mới, các phiên khác bị đăng xuất; tải lại /me để must_change_password được xóa.
    // Bỏ cờ ngay để trang hồ sơ không nháy lời nhắc cũ trong lúc /me tải lại.
    queryClient.setQueryData<CurrentCitizen | null>(CURRENT_CITIZEN_QUERY_KEY, (old) =>
      old ? { ...old, must_change_password: false } : old,
    );
    emitCitizenSession("signed-in");
    toast.success("Đã đổi mật khẩu. Các phiên đăng nhập khác đã bị đăng xuất.");
    // Đổi xong tới trang định vào lúc đăng nhập (?next=, xem useSignedInRedirect), mặc định trang hồ sơ.
    const next = new URLSearchParams(window.location.search).get("next");
    const target = safeNextPath(next, window.location.origin, CITIZEN_PROFILE);
    router.replace(target.startsWith(CITIZEN_PASSWORD) ? CITIZEN_PROFILE : target);
  }

  if (!citizen) {
    if (guest) return null;
    // /api/me lỗi mạng / 5xx (chưa rõ có phiên): báo lỗi kèm thử lại thay vì skeleton mãi.
    if (error) return <LoadError message={error.message} onRetry={() => void refetch()} />;
    return <Skeleton className="mx-auto h-72 w-full max-w-sm" />;
  }

  return (
    <div className="flex flex-1 items-start justify-center sm:items-center">
      <Card className="w-full max-w-sm">
        <CardHeader>
          <CardTitle>Đổi mật khẩu</CardTitle>
          <CardDescription>
            {citizen.must_change_password
              ? "Tài khoản của bạn cần đổi mật khẩu trước khi sử dụng."
              : "Đặt mật khẩu mới cho tài khoản của bạn."}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <ChangePasswordForm onSubmit={submit} />
        </CardContent>
        <CardFooter className="justify-center">
          {/* Đang bị bắt đổi thì không dùng được trang khác: vẫn phải thoát được (máy dùng chung, nhầm tài khoản). */}
          {citizen.must_change_password ? (
            <Button variant="ghost" onClick={() => void logoutCitizen()}>
              Đăng xuất
            </Button>
          ) : (
            <Link href={CITIZEN_PROFILE} className={buttonVariants({ variant: "ghost" })}>
              Quay lại
            </Link>
          )}
        </CardFooter>
      </Card>
    </div>
  );
}
