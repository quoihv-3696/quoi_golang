import { ChevronRight } from "lucide-react";
import Link from "next/link";
import { Fragment } from "react";

import { CITIZENS_HOME, STAFF_HOME } from "@/components/users/user-paths";

type UserBreadcrumbProps = {
  kind: "staff" | "citizen";
  // Tên mục cuối (tên người dùng / "Thêm …"); đang tải thì "…".
  current: string;
};

// Người dùng › Cán bộ | Công dân › <tên>. "Người dùng" dẫn về danh sách cùng loại (mục Người dùng chuyển về cán bộ).
export function UserBreadcrumb({ kind, current }: UserBreadcrumbProps) {
  const listHref = kind === "staff" ? STAFF_HOME : CITIZENS_HOME;
  const items: { label: string; href?: string }[] = [
    { label: "Người dùng", href: STAFF_HOME },
    { label: kind === "staff" ? "Cán bộ" : "Công dân", href: listHref },
    { label: current },
  ];
  return (
    <nav aria-label="Đường dẫn" className="text-muted-foreground text-sm">
      <ol className="flex flex-wrap items-center gap-1">
        {items.map((item, i) => (
          <Fragment key={i}>
            {i > 0 && <ChevronRight className="size-3.5" aria-hidden />}
            <li className="min-w-0">
              {item.href ? (
                <Link href={item.href} className="hover:text-foreground hover:underline">
                  {item.label}
                </Link>
              ) : (
                <span aria-current="page" className="text-foreground font-medium">
                  {item.label}
                </span>
              )}
            </li>
          </Fragment>
        ))}
      </ol>
    </nav>
  );
}
