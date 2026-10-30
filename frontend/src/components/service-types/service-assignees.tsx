"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { UserPlus } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { DataTable, type DataTableColumn } from "@/components/data-table/data-table";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { isStaffRole, STAFF_ROLE_LABELS } from "@/lib/admin-roles";
import { DEPARTMENTS_QUERY_KEY, fetchDepartmentMembers } from "@/lib/departments";
import {
  addServiceAssignee,
  fetchServiceAssignees,
  removeServiceAssignee,
  type ServiceAssignee,
  SERVICE_TYPES_QUERY_KEY,
} from "@/lib/service-types";

type ServiceAssigneesProps = {
  serviceId: number;
  // Phòng ban tiếp nhận của dịch vụ: ứng viên phụ trách là cán bộ của phòng này.
  departmentId: number;
};

const roleLabel = (role?: string) => (isStaffRole(role) ? STAFF_ROLE_LABELS[role] : role);

// Cán bộ phụ trách dịch vụ: hồ sơ mới của dịch vụ được giao cho những người này. Super admin và manager (phòng mình) đều
// thêm / gỡ được.
export function ServiceAssignees({ serviceId, departmentId }: ServiceAssigneesProps) {
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [pendingId, setPendingId] = useState<number>();
  const assignees = useQuery({
    queryKey: [...SERVICE_TYPES_QUERY_KEY, serviceId, "assignees"],
    queryFn: () => fetchServiceAssignees(serviceId),
  });
  // Ứng viên: thành viên phòng đang hoạt động (staff / manager), chưa được phân công.
  const members = useQuery({
    queryKey: [...DEPARTMENTS_QUERY_KEY, departmentId, "members"],
    queryFn: () => fetchDepartmentMembers(departmentId),
    enabled: open,
  });
  const assigned = new Set((assignees.data ?? []).map((a) => a.id));
  const candidates = (members.data ?? []).filter(
    (m) => m.status === "active" && (m.role === "staff" || m.role === "manager") && !assigned.has(m.id),
  );
  // Làm mới cả danh sách dịch vụ và chi tiết (cột / cảnh báo "số cán bộ phụ trách").
  const refresh = () => queryClient.invalidateQueries({ queryKey: SERVICE_TYPES_QUERY_KEY });

  async function add(id: number, name: string) {
    setPendingId(id);
    try {
      await addServiceAssignee(serviceId, id);
      toast.success(`Đã thêm ${name} phụ trách dịch vụ.`);
      await refresh();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Chưa thêm được cán bộ phụ trách.");
      // Cán bộ có thể vừa bị khóa / chuyển phòng hoặc đã được người khác gán: tải lại cả ứng viên lẫn danh sách.
      await Promise.all([refresh(), members.refetch()]);
    } finally {
      setPendingId(undefined);
    }
  }

  async function remove(assignee: ServiceAssignee) {
    await removeServiceAssignee(serviceId, assignee.id ?? 0);
    toast.success(`Đã bỏ ${assignee.full_name} khỏi phụ trách dịch vụ.`);
    await refresh();
  }

  const columns: DataTableColumn<ServiceAssignee>[] = [
    { id: "name", header: "Họ tên", cell: (a) => a.full_name },
    { id: "email", header: "Email", cell: (a) => a.email, className: "text-muted-foreground" },
    { id: "role", header: "Vai trò", cell: (a) => roleLabel(a.role) },
    {
      id: "status",
      header: "Trạng thái",
      cell: (a) => (a.status === "locked" ? <Badge variant="destructive">Đã khóa</Badge> : "Hoạt động"),
    },
    {
      id: "actions",
      header: <span className="sr-only">Thao tác</span>,
      className: "text-right",
      cell: (a) => (
        <ConfirmDialog
          title={`Bỏ ${a.full_name} khỏi phụ trách dịch vụ?`}
          description="Hồ sơ mới của dịch vụ sẽ không còn được giao cho cán bộ này."
          confirmLabel="Bỏ phụ trách"
          destructive
          onConfirm={() => remove(a)}
          trigger={
            <Button size="sm" variant="ghost">
              Bỏ
            </Button>
          }
        />
      ),
    },
  ];

  return (
    <section className="flex flex-col gap-3" aria-labelledby="assignees-heading">
      <div className="flex items-center justify-between gap-2">
        <h3 id="assignees-heading" className="text-lg font-semibold">
          Cán bộ phụ trách ({assignees.data?.length ?? 0})
        </h3>
        <Dialog open={open} onOpenChange={setOpen}>
          <DialogTrigger
            render={
              <Button size="sm">
                <UserPlus />
                Thêm cán bộ
              </Button>
            }
          />
          <DialogContent className="sm:max-w-lg">
            <DialogHeader>
              <DialogTitle>Thêm cán bộ phụ trách</DialogTitle>
              <DialogDescription>Chỉ hiện cán bộ đang hoạt động của phòng ban tiếp nhận dịch vụ.</DialogDescription>
            </DialogHeader>
            <ul className="flex max-h-80 flex-col gap-1 overflow-y-auto" aria-busy={members.isFetching}>
              {candidates.map((m) => (
                <li key={m.id} className="flex items-center justify-between gap-3 rounded-lg border p-2">
                  <div className="flex min-w-0 flex-col">
                    <span className="truncate font-medium">{m.full_name}</span>
                    <span className="text-muted-foreground truncate text-xs">
                      {m.email} · {roleLabel(m.role)}
                    </span>
                  </div>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={pendingId !== undefined}
                    onClick={() => add(m.id ?? 0, m.full_name ?? "cán bộ")}
                  >
                    {pendingId === m.id ? "Đang thêm…" : "Thêm"}
                  </Button>
                </li>
              ))}
              {members.data && candidates.length === 0 && (
                <li className="text-muted-foreground p-2 text-sm">Không còn cán bộ nào để thêm.</li>
              )}
              {members.error && <li className="text-destructive p-2 text-sm">{members.error.message}</li>}
            </ul>
          </DialogContent>
        </Dialog>
      </div>
      {assignees.error && <p className="text-destructive text-sm">{assignees.error.message}</p>}
      <DataTable
        columns={columns}
        rows={assignees.data}
        rowKey={(a) => a.id ?? 0}
        isLoading={assignees.isLoading}
        emptyMessage="Dịch vụ chưa có cán bộ phụ trách."
      />
    </section>
  );
}
