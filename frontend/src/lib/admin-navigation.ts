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

import type { StaffRole } from "@/lib/admin-roles";

export type NavItem = {
  title: string;
  href: string;
  icon: LucideIcon;
  roles: readonly StaffRole[];
};

const ALL_ROLES: readonly StaffRole[] = ["staff", "manager", "super_admin"];

// Menu theo ma trận quyền ở phase 05. Đây chỉ là hiển thị; API vẫn tự kiểm quyền từng route.
export const NAV_ITEMS: readonly NavItem[] = [
  { title: "Tổng quan", href: "/", icon: LayoutDashboard, roles: ALL_ROLES },
  { title: "Hồ sơ", href: "/applications", icon: FileText, roles: ALL_ROLES },
  { title: "Người dùng", href: "/users", icon: Users, roles: ["super_admin"] },
  { title: "Phòng ban", href: "/departments", icon: Building2, roles: ["manager", "super_admin"] },
  { title: "Dịch vụ", href: "/service-types", icon: Wrench, roles: ["manager", "super_admin"] },
  { title: "Nhật ký hoạt động", href: "/activity-logs", icon: History, roles: ["super_admin"] },
  // Manager chỉ export hồ sơ trong phạm vi của mình; import chỉ super admin.
  { title: "Import/Export", href: "/import-export", icon: ArrowLeftRight, roles: ["manager", "super_admin"] },
];

export function navigationFor(role: StaffRole): NavItem[] {
  return NAV_ITEMS.filter((item) => item.roles.includes(role));
}

// Mục menu ứng với đường dẫn hiện tại, khớp cả trang con (vd. /applications/12).
export function activeNavItem(pathname: string): NavItem | undefined {
  return NAV_ITEMS.find((item) =>
    item.href === "/" ? pathname === "/" : pathname === item.href || pathname.startsWith(item.href + "/"),
  );
}
