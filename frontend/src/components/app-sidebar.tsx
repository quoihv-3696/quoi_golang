"use client";

import { KeyRound, LogOut } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";

import { BrandMark } from "@/components/brand-mark";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
} from "@/components/ui/sidebar";
import { useChatUnreadCount } from "@/hooks/use-chat-unread-count";
import { useLogout } from "@/hooks/use-logout";
import { useUnseenApplicationCount } from "@/hooks/use-unseen-application-count";
import { STAFF_ROLE_LABELS } from "@/lib/admin-roles";
import { activeNavItem, navigationFor } from "@/lib/admin-navigation";
import { ADMIN_CHANGE_PASSWORD } from "@/lib/admin-paths";
import type { CurrentAdmin } from "@/lib/current-admin";

export function AppSidebar({ admin }: { admin: CurrentAdmin }) {
  const pathname = usePathname();
  const logout = useLogout();
  const active = activeNavItem(pathname);
  const unseen = useUnseenApplicationCount().data ?? 0;
  const chatUnread = useChatUnreadCount().data ?? 0;

  return (
    <Sidebar collapsible="icon">
      <SidebarHeader>
        {/* Thu gọn (icon mode) chỉ còn ô DV; tên và nhãn quản trị ẩn đi. */}
        <div className="flex items-center gap-2 px-1 py-1">
          <BrandMark size="sm" />
          <div className="flex min-w-0 flex-col group-data-[collapsible=icon]:hidden">
            <span className="truncate text-sm font-semibold">Dịch vụ công</span>
            <span className="text-muted-foreground text-xs">Trang quản trị</span>
          </div>
        </div>
      </SidebarHeader>
      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupContent>
            <SidebarMenu>
              {navigationFor(admin.role).map((item) => (
                <SidebarMenuItem key={item.href}>
                  <SidebarMenuButton
                    render={<Link href={item.href} />}
                    isActive={item.href === active?.href}
                    tooltip={item.title}
                  >
                    <item.icon />
                    <span>{item.title}</span>
                  </SidebarMenuButton>
                  {item.showsUnseenCount && unseen > 0 && (
                    <SidebarMenuBadge aria-label={`${unseen} hồ sơ mới chưa xem`}>
                      {unseen > 99 ? "99+" : unseen}
                    </SidebarMenuBadge>
                  )}
                  {item.showsChatUnread && chatUnread > 0 && (
                    <SidebarMenuBadge aria-label={`${chatUnread} tin nhắn chưa đọc`}>
                      {chatUnread > 9 ? "9+" : chatUnread}
                    </SidebarMenuBadge>
                  )}
                </SidebarMenuItem>
              ))}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>
      <SidebarFooter>
        <div className="flex flex-col px-2 py-1 text-sm group-data-[collapsible=icon]:hidden">
          <span className="truncate font-medium">{admin.full_name}</span>
          <span className="text-muted-foreground truncate text-xs">
            {STAFF_ROLE_LABELS[admin.role]}
            {admin.department && ` · ${admin.department.name}`}
          </span>
        </div>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton render={<Link href={ADMIN_CHANGE_PASSWORD} />} tooltip="Đổi mật khẩu">
              <KeyRound />
              <span>Đổi mật khẩu</span>
            </SidebarMenuButton>
          </SidebarMenuItem>
          <SidebarMenuItem>
            <SidebarMenuButton onClick={logout} tooltip="Đăng xuất">
              <LogOut />
              <span>Đăng xuất</span>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  );
}
