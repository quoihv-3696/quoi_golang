"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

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
import { activeNavItem, navigationFor } from "@/lib/admin-navigation";
import type { CurrentAdmin } from "@/lib/current-admin";

export function AppSidebar({ admin }: { admin: CurrentAdmin }) {
  const pathname = usePathname();
  const active = activeNavItem(pathname);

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
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  );
}
