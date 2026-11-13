"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { DataTable, type DataTableColumn } from "@/components/data-table/data-table";
import { AddMemberDialog } from "@/components/departments/add-member-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { isStaffRole, STAFF_ROLE_LABELS } from "@/lib/admin-roles";
import {
  type Department,
  type DepartmentMember,
  departmentUpdate,
  DEPARTMENTS_QUERY_KEY,
  fetchDepartmentMembers,
  removeDepartmentMember,
  updateDepartment,
} from "@/lib/departments";

type DepartmentMembersProps = {
  department: Department & { id: number };
  // Chỉ super admin thêm / gỡ / đặt trưởng phòng; manager chỉ xem.
  canManage: boolean;
};

// Bảng cán bộ trong phòng ban. Gỡ / chuyển bị chặn (409) khi cán bộ còn hồ sơ chưa trả kết quả — cột "Hồ sơ đang giữ".
export function DepartmentMembers({ department, canManage }: DepartmentMembersProps) {
  const queryClient = useQueryClient();
  const members = useQuery({
    queryKey: [...DEPARTMENTS_QUERY_KEY, department.id, "members"],
    queryFn: () => fetchDepartmentMembers(department.id),
  });
  const refresh = () => queryClient.invalidateQueries({ queryKey: DEPARTMENTS_QUERY_KEY });

  // Lỗi ném ra được ConfirmDialog báo bằng toast (gồm 409 "vừa được sửa ở nơi khác" → tải lại để thấy bản mới).
  async function setLeader(leaderId: number | null, done: string) {
    try {
      await updateDepartment(department.id, departmentUpdate(department, leaderId));
    } finally {
      await refresh();
    }
    toast.success(done);
  }

  async function remove(member: DepartmentMember) {
    await removeDepartmentMember(department.id, member.id ?? 0);
    toast.success(`Đã gỡ ${member.full_name} khỏi phòng ban.`);
    await refresh();
  }

  const columns: DataTableColumn<DepartmentMember>[] = [
    {
      id: "name",
      header: "Họ tên",
      cell: (m) => (
        <span className="flex items-center gap-2">
          {m.full_name}
          {m.is_leader && <Badge variant="secondary">Trưởng phòng</Badge>}
        </span>
      ),
    },
    { id: "email", header: "Email", cell: (m) => m.email, className: "text-muted-foreground" },
    { id: "role", header: "Vai trò", cell: (m) => (isStaffRole(m.role) ? STAFF_ROLE_LABELS[m.role] : m.role) },
    {
      id: "status",
      header: "Trạng thái",
      cell: (m) => (m.status === "locked" ? <Badge variant="destructive">Đã khóa</Badge> : "Hoạt động"),
    },
    { id: "open", header: "Hồ sơ đang giữ", cell: (m) => m.open_applications ?? 0, className: "text-right" },
  ];
  if (canManage) {
    columns.push({
      id: "actions",
      header: <span className="sr-only">Thao tác</span>,
      className: "text-right",
      cell: (m) => (
        <span className="flex justify-end gap-1">
          {m.role === "manager" && !m.is_leader && (
            <ConfirmDialog
              title="Đặt làm trưởng phòng?"
              description={`${m.full_name} sẽ là trưởng phòng ${department.name}.`}
              onConfirm={() => setLeader(m.id ?? null, `Đã đặt ${m.full_name} làm trưởng phòng.`)}
              trigger={
                <Button size="sm" variant="ghost">
                  Đặt trưởng phòng
                </Button>
              }
            />
          )}
          {m.is_leader && (
            <ConfirmDialog
              title="Bỏ trưởng phòng?"
              description={`${m.full_name} vẫn là thành viên phòng ban.`}
              onConfirm={() => setLeader(null, "Đã bỏ trưởng phòng.")}
              trigger={
                <Button size="sm" variant="ghost">
                  Bỏ trưởng phòng
                </Button>
              }
            />
          )}
          <ConfirmDialog
            title={`Gỡ ${m.full_name} khỏi phòng ban?`}
            description="Cán bộ sẽ không thuộc phòng nào và mất các phân công dịch vụ."
            confirmLabel="Gỡ"
            destructive
            onConfirm={() => remove(m)}
            trigger={
              <Button size="sm" variant="ghost">
                Gỡ
              </Button>
            }
          />
        </span>
      ),
    });
  }

  return (
    <section className="flex flex-col gap-3" aria-labelledby="members-heading">
      <div className="flex items-center justify-between gap-2">
        <h2 id="members-heading" className="text-lg font-semibold">
          Cán bộ ({members.data?.length ?? 0})
        </h2>
        {canManage && <AddMemberDialog departmentId={department.id} />}
      </div>
      {members.error && <p className="text-destructive text-sm">{members.error.message}</p>}
      <DataTable
        columns={columns}
        rows={members.data}
        rowKey={(m) => m.id ?? 0}
        isLoading={members.isLoading}
        emptyMessage="Phòng ban chưa có cán bộ."
      />
    </section>
  );
}
