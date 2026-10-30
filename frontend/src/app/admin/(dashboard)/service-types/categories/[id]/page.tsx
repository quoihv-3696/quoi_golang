"use client";

import { useQuery } from "@tanstack/react-query";
import { ArrowLeft } from "lucide-react";
import Link from "next/link";
import { useParams } from "next/navigation";

import { ServiceBreadcrumb } from "@/components/service-types/service-breadcrumb";
import { ServiceCategoryHeader } from "@/components/service-types/service-category-header";
import { ServiceTypeTable } from "@/components/service-types/service-type-table";
import { buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useCurrentAdmin } from "@/hooks/use-current-admin";
import { ADMIN_HOME } from "@/lib/admin-paths";
import { fetchServiceCategories, SERVICE_CATEGORIES_QUERY_KEY } from "@/lib/service-categories";

const LIST = `${ADMIN_HOME}/service-types`;

// Một nhóm dịch vụ: thông tin nhóm + bảng dịch vụ của nhóm. API không có GET nhóm theo id nên lấy từ danh sách nhóm.
export default function ServiceCategoryPage() {
  const { id } = useParams<{ id: string }>();
  const categoryId = Number(id);
  const { data: admin } = useCurrentAdmin();
  const isSuperAdmin = admin?.role === "super_admin";
  const categories = useQuery({ queryKey: SERVICE_CATEGORIES_QUERY_KEY, queryFn: fetchServiceCategories });
  const category = categories.data?.find((c) => c.id === categoryId);

  const back = (
    <Link href={LIST} className={buttonVariants({ variant: "ghost", size: "sm", className: "self-start" })}>
      <ArrowLeft />
      Nhóm dịch vụ
    </Link>
  );
  if (categories.isLoading) return <Skeleton className="h-40 w-full" />;
  if (!category?.id) {
    return (
      <div className="flex flex-col gap-3">
        {back}
        <p className="text-muted-foreground">{categories.error?.message ?? "Không tìm thấy nhóm dịch vụ."}</p>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-6">
      <ServiceBreadcrumb categoryId={category.id} />
      <ServiceCategoryHeader category={category} canEdit={isSuperAdmin} />
      <ServiceTypeTable
        categoryId={category.id}
        isSuperAdmin={isSuperAdmin}
        emptyMessage={
          isSuperAdmin ? "Nhóm này chưa có dịch vụ nào." : "Phòng ban của bạn chưa có dịch vụ nào trong nhóm này."
        }
      />
    </div>
  );
}
