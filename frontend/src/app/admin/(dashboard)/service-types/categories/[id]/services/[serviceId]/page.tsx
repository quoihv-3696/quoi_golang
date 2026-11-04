"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Trash2 } from "lucide-react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect } from "react";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { ServiceAssignees } from "@/components/service-types/service-assignees";
import { ServiceBreadcrumb } from "@/components/service-types/service-breadcrumb";
import { ServiceTypeForm } from "@/components/service-types/service-type-form";
import { categoryPath, servicePath } from "@/components/service-types/service-type-paths";
import { ADMIN_SERVICE_TYPES } from "@/lib/admin-paths";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useRefreshCategories } from "@/components/service-types/use-refresh-categories";
import { useCurrentAdmin } from "@/hooks/use-current-admin";
import { deleteServiceType, fetchServiceType, SERVICE_TYPES_QUERY_KEY } from "@/lib/service-types";

// Chi tiết dịch vụ dưới nhóm của nó: form + trường thông tin (super admin sửa, manager chỉ xem) và cán bộ phụ trách.
export default function ServiceTypeDetailPage() {
  const params = useParams<{ id: string; serviceId: string }>();
  const urlCategoryId = Number(params.id);
  const serviceId = Number(params.serviceId);
  const router = useRouter();
  const queryClient = useQueryClient();
  const refreshCategories = useRefreshCategories();
  const { data: admin } = useCurrentAdmin();
  const canEdit = admin?.role === "super_admin";
  const service = useQuery({
    queryKey: [...SERVICE_TYPES_QUERY_KEY, serviceId],
    queryFn: () => fetchServiceType(serviceId),
    enabled: Number.isInteger(serviceId) && serviceId > 0,
    retry: false,
  });
  const data = service.data;
  const realCategoryId = data?.category?.id;
  // URL sai nhóm (vd. dịch vụ vừa được chuyển sang nhóm khác, kể cả sau khi lưu ở trang này): thay bằng URL đúng.
  const misplaced = Boolean(data?.id && realCategoryId && realCategoryId !== urlCategoryId);
  useEffect(() => {
    if (misplaced && realCategoryId) router.replace(servicePath(realCategoryId, serviceId));
  }, [misplaced, realCategoryId, serviceId, router]);

  async function remove() {
    await deleteServiceType(serviceId);
    toast.success("Đã xóa dịch vụ.");
    // Bỏ cache của dịch vụ vừa xóa trước khi rời trang (không refetch ra 404), rồi làm mới danh sách.
    queryClient.removeQueries({ queryKey: [...SERVICE_TYPES_QUERY_KEY, serviceId] });
    // Super admin về trang nhóm; manager về danh sách phẳng.
    router.push(canEdit ? categoryPath(urlCategoryId) : ADMIN_SERVICE_TYPES);
    await refreshCategories(); // cả danh sách dịch vụ lẫn số dịch vụ của nhóm
  }

  if (service.isLoading || misplaced) return <Skeleton className="h-40 w-full" />;
  if (!data?.id) {
    return (
      <div className="flex flex-col gap-3">
        <ServiceBreadcrumb categoryId={urlCategoryId} />
        <p className="text-muted-foreground">{service.error?.message ?? "Không tìm thấy dịch vụ."}</p>
        <Link
          href={categoryPath(urlCategoryId)}
          className={buttonVariants({ variant: "outline", size: "sm", className: "self-start" })}
        >
          Về nhóm dịch vụ
        </Link>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-6">
      <ServiceBreadcrumb categoryId={urlCategoryId} current={data.name} />
      <div className="flex flex-wrap items-start justify-between gap-3">
        <h2 className="text-xl font-semibold">
          {data.name} <span className="text-muted-foreground font-normal">({data.code})</span>
        </h2>
        {canEdit && (
          <ConfirmDialog
            title={`Xóa ${data.name}?`}
            description="Chỉ xóa được khi không còn hồ sơ chưa trả kết quả. Các cán bộ phụ trách sẽ bị bỏ phân công."
            confirmLabel="Xóa dịch vụ"
            destructive
            onConfirm={remove}
            trigger={
              <Button variant="destructive">
                <Trash2 />
                Xóa
              </Button>
            }
          />
        )}
      </div>
      <ServiceTypeForm key={data.updated_at} service={data} readOnly={!canEdit} />
      {data.department?.id && <ServiceAssignees serviceId={data.id} departmentId={data.department.id} />}
    </div>
  );
}
