import {
  ArrowLeftRight,
  Building2,
  FileText,
  History,
  LayoutDashboard,
  type LucideIcon,
  MessageSquare,
  Users,
  Wrench,
} from "lucide-react";

import {
  ADMIN_ACTIVITY_LOGS,
  ADMIN_APPLICATIONS,
  ADMIN_DEPARTMENTS,
  ADMIN_HOME,
  ADMIN_IMPORT_EXPORT,
  ADMIN_MESSAGES,
  ADMIN_SERVICE_TYPES,
  ADMIN_USERS,
} from "@/lib/admin-paths";
import type { StaffRole } from "@/lib/admin-roles";

export type NavItem = {
  title: string;
  href: string;
  icon: LucideIcon;
  roles: readonly StaffRole[];
  // Mô tả ngắn hiện ở lối tắt trang tổng quan.
  description?: string;
  // Hiện badge số hồ sơ mới chưa xem (mục "Hồ sơ").
  showsUnseenCount?: boolean;
  // Hiện badge số tin nhắn chưa đọc (mục "Tin nhắn").
  showsChatUnread?: boolean;
};

const ALL_ROLES: readonly StaffRole[] = ["staff", "manager", "super_admin"];

// Menu theo ma trận quyền ở phase 05. Đây chỉ là hiển thị; API vẫn tự kiểm quyền từng route.
export const NAV_ITEMS: readonly NavItem[] = [
  {
    title: "Tổng quan",
    href: ADMIN_HOME,
    icon: LayoutDashboard,
    roles: ALL_ROLES,
    description: "Số liệu hồ sơ và lối tắt chức năng",
  },
  {
    title: "Hồ sơ",
    href: ADMIN_APPLICATIONS,
    icon: FileText,
    roles: ALL_ROLES,
    description: "Tiếp nhận, xử lý và trả kết quả hồ sơ",
    showsUnseenCount: true,
  },
  {
    title: "Tin nhắn",
    href: ADMIN_MESSAGES,
    icon: MessageSquare,
    roles: ALL_ROLES,
    description: "Trao đổi nội bộ giữa các cán bộ",
    showsChatUnread: true,
  },
  {
    title: "Người dùng",
    href: ADMIN_USERS,
    icon: Users,
    roles: ["super_admin"],
    description: "Tài khoản cán bộ và công dân",
  },
  {
    title: "Phòng ban",
    href: ADMIN_DEPARTMENTS,
    icon: Building2,
    roles: ["manager", "super_admin"],
    description: "Cơ cấu phòng ban và cán bộ phụ trách",
  },
  {
    title: "Dịch vụ",
    href: ADMIN_SERVICE_TYPES,
    icon: Wrench,
    roles: ["manager", "super_admin"],
    description: "Danh mục dịch vụ công và biểu mẫu hồ sơ",
  },
  {
    title: "Nhật ký hoạt động",
    href: ADMIN_ACTIVITY_LOGS,
    icon: History,
    roles: ["super_admin"],
    description: "Tra cứu thao tác của cán bộ",
  },
  // Manager chỉ export hồ sơ trong phạm vi của mình; import chỉ super admin.
  {
    title: "Import/Export",
    href: ADMIN_IMPORT_EXPORT,
    icon: ArrowLeftRight,
    roles: ["manager", "super_admin"],
    description: "Nhập và xuất dữ liệu hồ sơ dạng CSV",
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
