"use client";

import Link from "next/link";

import { Card, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { useCurrentAdmin } from "@/hooks/use-current-admin";
import { navigationFor } from "@/lib/admin-navigation";
import { ADMIN_HOME } from "@/lib/admin-paths";

// Trang chủ: lối tắt tới các chức năng mà role hiện tại được dùng.
export default function DashboardHomePage() {
  const { data: admin } = useCurrentAdmin();
  if (!admin) return null;

  const shortcuts = navigationFor(admin.role).filter((item) => item.href !== ADMIN_HOME);

  return (
    <div className="flex flex-col gap-4">
      <p className="text-muted-foreground">Xin chào {admin.full_name}. Chọn chức năng để bắt đầu.</p>
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {shortcuts.map((item) => (
          <Link key={item.href} href={item.href} className="focus-visible:ring-ring rounded-xl focus-visible:ring-2">
            <Card className="hover:bg-muted/50 h-full transition-colors">
              <CardHeader>
                <item.icon className="text-muted-foreground size-5" />
                <CardTitle>{item.title}</CardTitle>
                <CardDescription>{item.href}</CardDescription>
              </CardHeader>
            </Card>
          </Link>
        ))}
      </div>
    </div>
  );
}
