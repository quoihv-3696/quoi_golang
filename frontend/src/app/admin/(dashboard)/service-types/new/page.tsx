"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { useEffect } from "react";

import { newServicePath } from "@/components/service-types/service-type-paths";
import { ADMIN_SERVICE_TYPES } from "@/lib/admin-paths";
import { Skeleton } from "@/components/ui/skeleton";

// Link cũ /service-types/new[?category_id=]: chuyển sang trang tạo dịch vụ nằm dưới nhóm, hoặc về danh sách nếu không có nhóm.
export default function LegacyNewServiceTypePage() {
  const router = useRouter();
  const raw = Number(useSearchParams().get("category_id"));
  const categoryId = Number.isInteger(raw) && raw > 0 ? raw : undefined;
  useEffect(() => {
    router.replace(categoryId ? newServicePath(categoryId) : ADMIN_SERVICE_TYPES);
  }, [categoryId, router]);
  return <Skeleton className="h-40 w-full" />;
}
