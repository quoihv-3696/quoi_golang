"use client";

import { ServiceCategoryTable } from "@/components/service-types/service-category-table";
import { ServiceTypeTable } from "@/components/service-types/service-type-table";
import { Skeleton } from "@/components/ui/skeleton";
import { useCurrentAdmin } from "@/hooks/use-current-admin";

// Super admin làm việc theo nhóm: bảng nhóm dịch vụ, bấm vào nhóm để xem / thêm dịch vụ của nhóm.
// Manager giữ danh sách phẳng dịch vụ phòng mình (API giới hạn theo phòng ban), không có nút tạo.
export default function ServiceTypesPage() {
  const { data: admin, isLoading } = useCurrentAdmin();
  if (isLoading) return <Skeleton className="h-40 w-full" />;
  if (admin?.role === "super_admin") return <ServiceCategoryTable />;
  return <ServiceTypeTable isSuperAdmin={false} emptyMessage="Phòng ban của bạn chưa có dịch vụ nào." />;
}
