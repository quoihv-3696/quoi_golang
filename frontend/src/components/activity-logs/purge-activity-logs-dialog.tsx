"use client";

import { useQueryClient } from "@tanstack/react-query";
import { Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import {
  ACTIVITY_LOG_RETENTION_DAYS,
  ACTIVITY_LOGS_QUERY_KEY,
  formatDate,
  purgeActivityLogs,
  vietnamDate,
} from "@/lib/activity-logs";

// Dialog "Xóa log cũ": chọn mốc ngày (chỉ được cũ hơn 30 ngày) rồi xóa vĩnh viễn nhật ký trước mốc đó.
// API vẫn tự kiểm mốc; kiểm ở đây chỉ để báo lỗi sớm.
export function PurgeActivityLogsDialog() {
  const queryClient = useQueryClient();
  const { setParams } = useTableSearchParams();
  const [open, setOpen] = useState(false);
  const [before, setBefore] = useState("");
  const [error, setError] = useState<string>();
  const [pending, setPending] = useState(false);
  const latest = vietnamDate(-ACTIVITY_LOG_RETENTION_DAYS);

  function handleOpenChange(next: boolean) {
    if (pending) return;
    if (next) {
      setBefore(latest);
      setError(undefined);
    }
    setOpen(next);
  }

  async function purge(event: React.FormEvent) {
    event.preventDefault();
    if (!before || before > latest) {
      setError(
        `Chỉ được xóa nhật ký cũ hơn ${ACTIVITY_LOG_RETENTION_DAYS} ngày: chọn ngày ${formatDate(latest)} trở về trước.`,
      );
      return;
    }
    setPending(true);
    try {
      const deleted = await purgeActivityLogs(before);
      toast.success(
        deleted > 0
          ? `Đã xóa ${deleted} dòng nhật ký trước ngày ${formatDate(before)}.`
          : `Không có nhật ký nào trước ngày ${formatDate(before)}.`,
      );
      setOpen(false);
      // Số dòng giảm nên trang đang xem có thể không còn: giữ bộ lọc, quay về trang 1.
      setParams({});
      await queryClient.invalidateQueries({ queryKey: ACTIVITY_LOGS_QUERY_KEY });
    } catch (err) {
      setError(err instanceof Error ? err.message : "Chưa xóa được nhật ký, vui lòng thử lại.");
    } finally {
      setPending(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogTrigger
        render={
          <Button variant="outline">
            <Trash2 />
            Xóa log cũ
          </Button>
        }
      />
      <DialogContent>
        <form onSubmit={purge} noValidate className="grid gap-4">
          <DialogHeader>
            <DialogTitle>Xóa nhật ký cũ</DialogTitle>
            <DialogDescription>
              Xóa vĩnh viễn mọi nhật ký trước ngày đã chọn. Chỉ xóa được nhật ký cũ hơn {ACTIVITY_LOG_RETENTION_DAYS}{" "}
              ngày; lần xóa này cũng được ghi vào nhật ký.
            </DialogDescription>
          </DialogHeader>
          <Field data-invalid={Boolean(error)}>
            <FieldLabel htmlFor="purge-before">Xóa nhật ký trước ngày</FieldLabel>
            <Input
              id="purge-before"
              type="date"
              value={before}
              max={latest}
              onChange={(event) => {
                setBefore(event.target.value);
                setError(undefined);
              }}
              aria-invalid={Boolean(error)}
            />
            {error && <FieldError>{error}</FieldError>}
          </Field>
          <DialogFooter>
            <DialogClose render={<Button type="button" variant="outline" disabled={pending} />}>Hủy</DialogClose>
            <Button type="submit" variant="destructive" disabled={pending}>
              {pending ? "Đang xóa…" : "Xóa vĩnh viễn"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
