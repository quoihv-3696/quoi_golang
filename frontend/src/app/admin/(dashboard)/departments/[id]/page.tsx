"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Pencil, Trash2 } from "lucide-react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { DepartmentFormDialog } from "@/components/departments/department-form-dialog";
import { DepartmentMembers } from "@/components/departments/department-members";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useCurrentAdmin } from "@/hooks/use-current-admin";
import { ADMIN_DEPARTMENTS } from "@/lib/admin-paths";
import { deleteDepartment, DEPARTMENTS_QUERY_KEY, fetchDepartment } from "@/lib/departments";

// Chi tiết phòng ban: thông tin, sửa / xóa (super admin) và danh sách cán bộ.
export default function DepartmentDetailPage() {
  const { id } = useParams<{ id: string }>();
  const departmentId = Number(id);
  const router = useRouter();
  const queryClient = useQueryClient();
  const { data: admin } = useCurrentAdmin();
  const canManage = admin?.role === "super_admin";
  const department = useQuery({
    queryKey: [...DEPARTMENTS_QUERY_KEY, departmentId],
    queryFn: () => fetchDepartment(departmentId),
    enabled: Number.isInteger(departmentId) && departmentId > 0,
    retry: false,
  });

  async function remove() {
    await deleteDepartment(departmentId);
    toast.success("Đã xóa phòng ban.");
    // Bỏ cache của phòng vừa xóa trước khi rời trang (không refetch ra 404), rồi làm mới danh sách.
    queryClient.removeQueries({ queryKey: [...DEPARTMENTS_QUERY_KEY, departmentId] });
    router.push(ADMIN_DEPARTMENTS);
    await queryClient.invalidateQueries({ queryKey: DEPARTMENTS_QUERY_KEY });
  }

  const back = (
    <Link
      href={ADMIN_DEPARTMENTS}
      className={buttonVariants({ variant: "ghost", size: "sm", className: "self-start" })}
    >
      <ArrowLeft />
      Danh sách phòng ban
    </Link>
  );
  if (department.isLoading) return <Skeleton className="h-40 w-full" />;
  const data = department.data;
  if (!data?.id) {
    return (
      <div className="flex flex-col gap-3">
        {back}
        <p className="text-muted-foreground">{department.error?.message ?? "Không tìm thấy phòng ban."}</p>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-6">
      {back}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h2 className="text-xl font-semibold">
            {data.name} <span className="text-muted-foreground font-normal">({data.code})</span>
          </h2>
          <p className="text-muted-foreground text-sm">{data.address || "Chưa có địa chỉ"}</p>
          <p className="text-sm">Trưởng phòng: {data.leader?.full_name ?? "Chưa có"}</p>
        </div>
        {canManage && (
          <div className="flex gap-2">
            <DepartmentFormDialog
              department={data}
              onSaved={() => queryClient.invalidateQueries({ queryKey: DEPARTMENTS_QUERY_KEY })}
              trigger={
                <Button variant="outline">
                  <Pencil />
                  Sửa
                </Button>
              }
            />
            <ConfirmDialog
              title={`Xóa ${data.name}?`}
              description="Chỉ xóa được khi không còn hồ sơ chưa trả kết quả. Cán bộ sẽ được gỡ khỏi phòng, dịch vụ của phòng bị tắt (không xóa)."
              confirmLabel="Xóa phòng ban"
              destructive
              onConfirm={remove}
              trigger={
                <Button variant="destructive">
                  <Trash2 />
                  Xóa
                </Button>
              }
            />
          </div>
        )}
      </div>
      <DepartmentMembers department={{ ...data, id: data.id }} canManage={canManage} />
    </div>
  );
}
