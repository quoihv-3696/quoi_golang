import {
  ArrowLeftRight,
  Building2,
  FileText,
  History,
  LayoutDashboard,
  type LucideIcon,
  Users,
  Wrench,
} from "lucide-react";

import { ADMIN_HOME } from "@/lib/admin-paths";
import type { StaffRole } from "@/lib/admin-roles";

export type NavItem = {
  title: string;
  href: string;
  icon: LucideIcon;
  roles: readonly StaffRole[];
  // Hiện badge số hồ sơ mới chưa xem (mục "Hồ sơ").
  showsUnseenCount?: boolean;
};

const ALL_ROLES: readonly StaffRole[] = ["staff", "manager", "super_admin"];

// Menu theo ma trận quyền ở phase 05. Đây chỉ là hiển thị; API vẫn tự kiểm quyền từng route.
export const NAV_ITEMS: readonly NavItem[] = [
  { title: "Tổng quan", href: ADMIN_HOME, icon: LayoutDashboard, roles: ALL_ROLES },
  {
    title: "Hồ sơ",
    href: `${ADMIN_HOME}/applications`,
    icon: FileText,
    roles: ALL_ROLES,
    showsUnseenCount: true,
  },
  { title: "Người dùng", href: `${ADMIN_HOME}/users`, icon: Users, roles: ["super_admin"] },
  { title: "Phòng ban", href: `${ADMIN_HOME}/departments`, icon: Building2, roles: ["manager", "super_admin"] },
  { title: "Dịch vụ", href: `${ADMIN_HOME}/service-types`, icon: Wrench, roles: ["manager", "super_admin"] },
  { title: "Nhật ký hoạt động", href: `${ADMIN_HOME}/activity-logs`, icon: History, roles: ["super_admin"] },
  // Manager chỉ export hồ sơ trong phạm vi của mình; import chỉ super admin.
  {
    title: "Import/Export",
    href: `${ADMIN_HOME}/import-export`,
    icon: ArrowLeftRight,
    roles: ["manager", "super_admin"],
  },
];

export function navigationFor(role: StaffRole): NavItem[] {
  return NAV_ITEMS.filter((item) => item.roles.includes(role));
}

// Mục menu ứng với đường dẫn hiện tại, khớp cả trang con (vd. /admin/applications/12).
export function activeNavItem(pathname: string): NavItem | undefined {
  return NAV_ITEMS.find((item) =>
    item.href === ADMIN_HOME ? pathname === ADMIN_HOME : pathname === item.href || pathname.startsWith(item.href + "/"),
  );
}
