"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { useEffect } from "react";

import { useCurrentCitizen } from "@/hooks/use-current-citizen";
import { CITIZEN_AUTH_PAGES, CITIZEN_PASSWORD } from "@/lib/citizen-paths";
import { safeNextPath } from "@/lib/safe-next-path";

// useSignedInRedirect dùng ở trang đăng nhập / đăng ký: khi đã có phiên hợp lệ (vừa đăng nhập xong, hoặc mở lại trang
// khi đang đăng nhập) thì chuyển về ?next= cùng origin, mặc định trang chủ công dân; tài khoản phải đổi mật khẩu (tạo hộ,
// cấp lại mật khẩu) đi thẳng tới trang đổi mật khẩu như trang quản trị, đổi xong mới tới ?next=. Chờ GET /api/me xác
// nhận chứ không chỉ xem có token: token cũ đã hết hạn sẽ bị xóa thay vì đẩy người dùng ra khỏi trang đăng nhập.
// Trả "?next=..." để giữ đích đến khi đổi qua lại giữa hai trang.
export function useSignedInRedirect(): string {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { citizen } = useCurrentCitizen();
  const next = searchParams.get("next");

  useEffect(() => {
    if (!citizen) return;
    if (citizen.must_change_password) {
      // Giữ ?next= để đổi mật khẩu xong tới đúng trang định vào (CitizenPasswordView kiểm lại cùng origin).
      router.replace(next ? `${CITIZEN_PASSWORD}?next=${encodeURIComponent(next)}` : CITIZEN_PASSWORD);
      return;
    }
    const target = safeNextPath(next, window.location.origin, "/");
    // ?next= trỏ về chính trang đăng nhập / đăng ký thì về trang chủ, kẻo đứng yên ở form khi đã đăng nhập.
    router.replace(CITIZEN_AUTH_PAGES.some((page) => target === page || target.startsWith(page + "?")) ? "/" : target);
  }, [citizen, next, router]);

  return next ? `?next=${encodeURIComponent(next)}` : "";
}
