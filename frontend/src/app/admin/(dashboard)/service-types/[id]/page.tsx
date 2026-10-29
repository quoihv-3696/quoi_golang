"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Trash2 } from "lucide-react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { ServiceAssignees } from "@/components/service-types/service-assignees";
import { ServiceTypeForm } from "@/components/service-types/service-type-form";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useCurrentAdmin } from "@/hooks/use-current-admin";
import { ADMIN_HOME } from "@/lib/admin-paths";
import { deleteServiceType, fetchServiceType, SERVICE_TYPES_QUERY_KEY } from "@/lib/service-types";

const LIST = `${ADMIN_HOME}/service-types`;

// Chi tiết dịch vụ: form + trường thông tin (super admin sửa, manager chỉ xem) và cán bộ phụ trách.
export default function ServiceTypeDetailPage() {
  const { id } = useParams<{ id: string }>();
  const serviceId = Number(id);
  const router = useRouter();
  const queryClient = useQueryClient();
  const { data: admin } = useCurrentAdmin();
  const canEdit = admin?.role === "super_admin";
  const service = useQuery({
    queryKey: [...SERVICE_TYPES_QUERY_KEY, serviceId],
    queryFn: () => fetchServiceType(serviceId),
    enabled: Number.isInteger(serviceId) && serviceId > 0,
    retry: false,
  });

  async function remove() {
    await deleteServiceType(serviceId);
    toast.success("Đã xóa dịch vụ.");
    // Bỏ cache của dịch vụ vừa xóa trước khi rời trang (không refetch ra 404), rồi làm mới danh sách.
    queryClient.removeQueries({ queryKey: [...SERVICE_TYPES_QUERY_KEY, serviceId] });
    router.push(LIST);
    await queryClient.invalidateQueries({ queryKey: SERVICE_TYPES_QUERY_KEY });
  }

  const back = (
    <Link href={LIST} className={buttonVariants({ variant: "ghost", size: "sm", className: "self-start" })}>
      <ArrowLeft />
      Danh sách dịch vụ
    </Link>
  );
  if (service.isLoading) return <Skeleton className="h-40 w-full" />;
  const data = service.data;
  if (!data?.id) {
    return (
      <div className="flex flex-col gap-3">
        {back}
        <p className="text-muted-foreground">{service.error?.message ?? "Không tìm thấy dịch vụ."}</p>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-6">
      {back}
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
