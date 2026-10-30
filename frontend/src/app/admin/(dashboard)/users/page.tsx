import { redirect } from "next/navigation";

import { STAFF_HOME } from "@/components/users/user-paths";

// Mục Người dùng mở danh sách cán bộ; danh sách công dân là tab bên cạnh.
export default function UsersPage() {
  redirect(STAFF_HOME);
}
