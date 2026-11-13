"use client";

import { Menu } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";

import { BrandMark } from "@/components/brand-mark";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { citizenNavLinks, isActive } from "@/lib/citizen-nav";
import { cn } from "@/lib/utils";

// Menu công dân cho màn hẹp (< sm), nơi thanh menu ngang bị ẩn. Danh sách link và điều kiện hiển thị dùng chung
// với header qua citizenNavLinks.
export function CitizenMobileNav({ signedIn, mustChangePassword }: { signedIn: boolean; mustChangePassword: boolean }) {
  const pathname = usePathname();
  const [open, setOpen] = useState(false);
  const links = citizenNavLinks({ signedIn, mustChangePassword });

  // Đóng khi đường dẫn đổi (back/forward); bấm link thì onClick đã đóng, kể cả khi link trỏ về chính trang đang mở.
  const [openedAt, setOpenedAt] = useState(pathname);
  if (openedAt !== pathname) {
    setOpenedAt(pathname);
    setOpen(false);
  }

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger render={<Button variant="ghost" size="icon" className="sm:hidden" aria-label="Mở menu" />}>
        <Menu />
      </SheetTrigger>
      <SheetContent side="left" showCloseButton>
        <SheetHeader>
          <SheetTitle>
            <BrandMark size="sm" withText />
          </SheetTitle>
          <SheetDescription className="sr-only">Menu điều hướng</SheetDescription>
        </SheetHeader>
        <nav aria-label="Menu chính" className="flex flex-col gap-1 px-2">
          {links.map(({ href, label }) => {
            const active = isActive(pathname, href);
            return (
              <Link
                key={href}
                href={href}
                onClick={() => setOpen(false)}
                aria-current={active ? "page" : undefined}
                className={cn(
                  "focus-visible:ring-ring rounded-md px-3 py-2 text-sm outline-none focus-visible:ring-2",
                  active ? "bg-primary-soft text-primary-soft-foreground font-medium" : "hover:bg-muted",
                )}
              >
                {label}
              </Link>
            );
          })}
        </nav>
      </SheetContent>
    </Sheet>
  );
}
