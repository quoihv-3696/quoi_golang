"use client";

import { useQuery } from "@tanstack/react-query";
import { useParams } from "next/navigation";

import { ServiceBreadcrumb } from "@/components/service-types/service-breadcrumb";
import { ServiceTypeForm } from "@/components/service-types/service-type-form";
import { Skeleton } from "@/components/ui/skeleton";
import { useCurrentAdmin } from "@/hooks/use-current-admin";
import { fetchServiceCategories, SERVICE_CATEGORIES_QUERY_KEY } from "@/lib/service-categories";

// Tạo dịch vụ trong một nhóm (chỉ super admin; API cũng chặn các vai trò khác). Nhóm lấy từ đường dẫn.
export default function NewServiceTypePage() {
  const { id } = useParams<{ id: string }>();
  const categoryId = Number(id);
  const { data: admin, isLoading } = useCurrentAdmin();
  const categories = useQuery({ queryKey: SERVICE_CATEGORIES_QUERY_KEY, queryFn: fetchServiceCategories });
  if (isLoading || categories.isLoading) return <Skeleton className="h-40 w-full" />;
  const found = categories.data?.some((c) => c.id === categoryId);
  if (!found) {
    return <p className="text-muted-foreground">{categories.error?.message ?? "Không tìm thấy nhóm dịch vụ."}</p>;
  }
  return (
    <div className="flex flex-col gap-6">
      <ServiceBreadcrumb categoryId={categoryId} current="Thêm dịch vụ" />
      {admin?.role === "super_admin" ? (
        <>
          <h2 className="text-xl font-semibold">Thêm dịch vụ</h2>
          <ServiceTypeForm defaultCategoryId={categoryId} />
        </>
      ) : (
        <p className="text-muted-foreground">Chỉ quản trị hệ thống được thêm dịch vụ.</p>
      )}
    </div>
  );
}
