import Link from "next/link";

import { navigationFor } from "@/lib/admin-navigation";
import { ADMIN_HOME } from "@/lib/admin-paths";
import type { StaffRole } from "@/lib/admin-roles";

// Lối tắt tới các chức năng mà vai trò hiện tại được dùng.
export function RoleShortcutCards({ role }: { role: StaffRole }) {
  const shortcuts = navigationFor(role).filter((item) => item.href !== ADMIN_HOME);

  return (
    <section aria-labelledby="shortcuts-heading" className="flex flex-col gap-3">
      <h2 id="shortcuts-heading" className="text-lg font-semibold">
        Lối tắt
      </h2>
      <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {shortcuts.map((item) => (
          <li key={item.href}>
            <Link
              href={item.href}
              className="focus-visible:ring-ring bg-card hover:bg-muted/50 flex h-full items-start gap-3 rounded-xl border p-4 transition-colors outline-none focus-visible:ring-2"
            >
              <span className="bg-primary-soft text-primary-soft-foreground flex size-10 shrink-0 items-center justify-center rounded-lg">
                <item.icon className="size-5" aria-hidden />
              </span>
              <span className="flex min-w-0 flex-col gap-0.5">
                <span className="font-medium">{item.title}</span>
                {item.description && <span className="text-muted-foreground text-sm">{item.description}</span>}
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
