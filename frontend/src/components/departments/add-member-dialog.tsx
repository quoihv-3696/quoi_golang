"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { UserPlus } from "lucide-react";
import { useDeferredValue, useState } from "react";
import { toast } from "sonner";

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
import { Input } from "@/components/ui/input";
import { isStaffRole, STAFF_ROLE_LABELS } from "@/lib/admin-roles";
import {
  addDepartmentMember,
  DEPARTMENTS_QUERY_KEY,
  fetchStaffCandidates,
  type StaffCandidate,
} from "@/lib/departments";

// Dialog thêm cán bộ: tìm theo tên / email trong số staff / manager không thuộc phòng này. Người đang ở phòng khác
// được chuyển sang (API chặn 409 nếu còn hồ sơ chưa trả kết quả hoặc đang làm trưởng phòng cũ).
export function AddMemberDialog({ departmentId }: { departmentId: number }) {
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const [pendingId, setPendingId] = useState<number>();
  const search = useDeferredValue(q.trim());
  const candidates = useQuery({
    queryKey: [...DEPARTMENTS_QUERY_KEY, departmentId, "candidates", search],
    queryFn: () => fetchStaffCandidates(departmentId, search),
    enabled: open,
  });

  async function add(candidate: StaffCandidate) {
    if (!candidate.id) return;
    setPendingId(candidate.id);
    try {
      await addDepartmentMember(departmentId, candidate.id);
      toast.success(
        candidate.department ? `Đã chuyển ${candidate.full_name} sang phòng này.` : `Đã thêm ${candidate.full_name}.`,
      );
      await queryClient.invalidateQueries({ queryKey: DEPARTMENTS_QUERY_KEY });
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Chưa thêm được cán bộ.");
    } finally {
      setPendingId(undefined);
    }
  }

  return (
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
          <DialogTitle>Thêm cán bộ vào phòng ban</DialogTitle>
          <DialogDescription>
            Cán bộ đang ở phòng khác sẽ được chuyển sang và mất phân công dịch vụ cũ.
          </DialogDescription>
        </DialogHeader>
        <Input
          type="search"
          value={q}
          onChange={(event) => setQ(event.target.value)}
          placeholder="Tìm theo họ tên hoặc email…"
          aria-label="Tìm cán bộ"
        />
        <ul className="flex max-h-80 flex-col gap-1 overflow-y-auto" aria-busy={candidates.isFetching}>
          {candidates.data?.map((candidate) => (
            <li key={candidate.id} className="flex items-center justify-between gap-3 rounded-lg border p-2">
              <div className="flex min-w-0 flex-col">
                <span className="truncate font-medium">{candidate.full_name}</span>
                <span className="text-muted-foreground truncate text-xs">{candidate.email}</span>
                {candidate.department && (
                  <span className="text-xs text-amber-700 dark:text-amber-300">
                    Đang ở {candidate.department.name} — sẽ chuyển sang phòng này
                  </span>
                )}
              </div>
              <div className="flex shrink-0 items-center gap-2">
                <Badge variant="secondary">
                  {isStaffRole(candidate.role) ? STAFF_ROLE_LABELS[candidate.role] : candidate.role}
                </Badge>
                <Button size="sm" variant="outline" disabled={pendingId !== undefined} onClick={() => add(candidate)}>
                  {pendingId === candidate.id ? "Đang thêm…" : candidate.department ? "Chuyển" : "Thêm"}
                </Button>
              </div>
            </li>
          ))}
          {candidates.data?.length === 0 && (
            <li className="text-muted-foreground p-2 text-sm">Không có cán bộ phù hợp.</li>
          )}
          {candidates.error && <li className="text-destructive p-2 text-sm">{candidates.error.message}</li>}
        </ul>
      </DialogContent>
    </Dialog>
  );
}
