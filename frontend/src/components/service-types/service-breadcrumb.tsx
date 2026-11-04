"use client";

import { useQuery } from "@tanstack/react-query";
import { ChevronRight } from "lucide-react";
import Link from "next/link";
import { Fragment } from "react";

import { categoryPath } from "@/components/service-types/service-type-paths";
import { ADMIN_SERVICE_TYPES } from "@/lib/admin-paths";
import { fetchServiceCategories, SERVICE_CATEGORIES_QUERY_KEY } from "@/lib/service-categories";

type ServiceBreadcrumbProps = {
  categoryId: number;
  // Tên mục cuối (dịch vụ / "Thêm dịch vụ"); bỏ trống thì nhóm là mục cuối (trang của nhóm).
  current?: string;
};

// Dịch vụ › Tên nhóm › Tên dịch vụ. Tên nhóm lấy từ danh sách nhóm đã cache (cùng query với các trang khác).
export function ServiceBreadcrumb({ categoryId, current }: ServiceBreadcrumbProps) {
  const categories = useQuery({ queryKey: SERVICE_CATEGORIES_QUERY_KEY, queryFn: fetchServiceCategories });
  const groupName = categories.data?.find((c) => c.id === categoryId)?.name ?? "…";
  const items: { label: string; href?: string }[] = [
    { label: "Dịch vụ", href: ADMIN_SERVICE_TYPES },
    { label: groupName, href: current ? categoryPath(categoryId) : undefined },
    ...(current ? [{ label: current }] : []),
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
