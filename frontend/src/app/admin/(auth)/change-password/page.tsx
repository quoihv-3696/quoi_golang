"use client";

import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";

import { ChangePasswordForm, type ChangePasswordValues } from "@/components/change-password-form";
import { Button, buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { CURRENT_ADMIN_QUERY_KEY, useCurrentAdmin } from "@/hooks/use-current-admin";
import { useLogout } from "@/hooks/use-logout";
import { ADMIN_HOME, ADMIN_LOGIN } from "@/lib/admin-paths";
import { api, apiErrorFields, apiErrorMessage } from "@/lib/api-client";

// Tài khoản mới cấp / vừa reset bị dẫn tới đây (must_change_password); cũng dùng để tự đổi mật khẩu.
export default function ChangePasswordPage() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const logout = useLogout();
  const { data: admin } = useCurrentAdmin();

  async function submit(values: ChangePasswordValues) {
    let result;
    try {
      result = await api.PUT("/admin/me/password", {
        body: { current_password: values.current_password, new_password: values.new_password },
      });
    } catch {
      toast.error("Không kết nối được máy chủ. Vui lòng thử lại.");
      return;
    }
    const { data, error, response } = result;
    if (response.status === 401) {
      // Hết phiên, hoặc mật khẩu vừa được đổi ở phiên khác (mọi token cũ đã bị thu hồi).
      toast.error(apiErrorMessage(error, "Phiên đăng nhập đã hết, vui lòng đăng nhập lại."));
      router.replace(ADMIN_LOGIN);
      return;
    }
    if (!data) {
      const fields = apiErrorFields(error);
      if (Object.keys(fields).length === 0)
        toast.error(apiErrorMessage(error, "Chưa đổi được mật khẩu, vui lòng thử lại."));
      return fields;
    }
    // API đã thay cookie bằng token mới; mọi phiên khác (máy khác) bị đăng xuất.
    await queryClient.invalidateQueries({ queryKey: CURRENT_ADMIN_QUERY_KEY });
    toast.success("Đã đổi mật khẩu. Các phiên đăng nhập khác đã bị đăng xuất.");
    router.replace(ADMIN_HOME);
  }

  return (
    <main className="bg-muted flex min-h-svh items-center justify-center p-4">
      <Card className="w-full max-w-sm">
        <CardHeader>
          <CardTitle>Đổi mật khẩu</CardTitle>
          <CardDescription>
            {admin?.must_change_password
              ? "Tài khoản của bạn cần đổi mật khẩu trước khi sử dụng."
              : "Đặt mật khẩu mới cho tài khoản của bạn."}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <ChangePasswordForm onSubmit={submit} />
        </CardContent>
        <CardFooter className="justify-center">
          {/* Đang bị bắt đổi thì không vào được trang nào khác: vẫn phải thoát được (máy dùng chung, nhầm tài khoản). */}
          {admin?.must_change_password ? (
            <Button variant="ghost" onClick={logout}>
              Đăng xuất
            </Button>
          ) : (
            <Link href={ADMIN_HOME} className={buttonVariants({ variant: "ghost" })}>
              Quay lại
            </Link>
          )}
        </CardFooter>
      </Card>
    </main>
  );
}
