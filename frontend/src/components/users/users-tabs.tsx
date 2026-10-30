"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { CITIZENS_HOME, STAFF_HOME } from "@/components/users/user-paths";
import { cn } from "@/lib/utils";

const TABS = [
  { label: "Cán bộ", href: STAFF_HOME },
  { label: "Công dân", href: CITIZENS_HOME },
];

// Hai danh sách của mục Người dùng, mỗi tab là một trang riêng (link) nên F5 / chia sẻ URL vẫn giữ đúng tab.
export function UsersTabs() {
  const pathname = usePathname();
  return (
    <nav aria-label="Loại tài khoản" className="flex gap-1 border-b">
      {TABS.map((tab) => {
        const active = pathname === tab.href;
        return (
          <Link
            key={tab.href}
            href={tab.href}
            aria-current={active ? "page" : undefined}
            className={cn(
              "-mb-px border-b-2 px-3 py-2 text-sm font-medium transition-colors",
              active
                ? "border-primary text-foreground"
                : "text-muted-foreground hover:text-foreground border-transparent",
            )}
          >
            {tab.label}
          </Link>
        );
      })}
    </nav>
  );
}
