import type { Metadata } from "next";

import { CitizenPasswordView } from "@/components/citizen/citizen-password-view";

export const metadata: Metadata = { title: "Đổi mật khẩu" };

export default function CitizenPasswordPage() {
  return <CitizenPasswordView />;
}
