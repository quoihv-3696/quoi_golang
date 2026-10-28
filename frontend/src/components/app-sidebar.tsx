"use client";

import { useQueryClient } from "@tanstack/react-query";
import { KeyRound, LogOut } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { toast } from "sonner";

import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
} from "@/components/ui/sidebar";
import { STAFF_ROLE_LABELS } from "@/lib/admin-roles";
import { api } from "@/lib/api-client";
import { activeNavItem, navigationFor } from "@/lib/admin-navigation";
import type { CurrentAdmin } from "@/lib/current-admin";

export function AppSidebar({ admin }: { admin: CurrentAdmin }) {
  const pathname = usePathname();
  const router = useRouter();
  const queryClient = useQueryClient();
  const active = activeNavItem(pathname);

  // API chặn token và xóa cookie; 401 nghĩa là phiên đã hết sẵn nên cũng coi như đã đăng xuất.
  async function logout() {
    let status: number;
    try {
      status = (await api.POST("/admin/auth/logout")).response.status;
    } catch {
      toast.error("Không kết nối được máy chủ. Vui lòng thử lại.");
      return;
    }
    if (status !== 204 && status !== 401) {
      toast.error("Chưa đăng xuất được, vui lòng thử lại.");
      return;
    }
    // Chuyển trang trước rồi mới xóa cache: xóa khi khung trang còn hiển thị sẽ gọi lại /me và nhảy sang /login?next=.
    router.replace("/login");
    queryClient.clear();
  }

  return (
    <Sidebar collapsible="icon">
      <SidebarHeader>
        <div className="flex flex-col px-2 py-1 group-data-[collapsible=icon]:hidden">
          <span className="font-semibold">Dịch vụ công</span>
          <span className="text-muted-foreground text-xs">Trang quản trị</span>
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
            <SidebarMenuButton render={<Link href="/change-password" />} tooltip="Đổi mật khẩu">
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
