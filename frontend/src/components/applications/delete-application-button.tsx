"use client";

import { useQueryClient } from "@tanstack/react-query";
import { Trash2 } from "lucide-react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { Button } from "@/components/ui/button";
import {
  ADMIN_APPLICATIONS_QUERY_KEY,
  adminApplicationDetailKey,
  deleteAdminApplication,
} from "@/lib/admin-applications";
import { ADMIN_HOME } from "@/lib/admin-paths";

// "Xóa hồ sơ" (chỉ super admin, chỉ hồ sơ đã trả kết quả): xóa mềm (ẩn khỏi mọi danh sách, dữ liệu vẫn lưu) rồi về danh sách.
export function DeleteApplicationButton({ id, code }: { id: number; code: string }) {
  const router = useRouter();
  const queryClient = useQueryClient();
  return (
    <ConfirmDialog
      title={`Xóa hồ sơ ${code}?`}
      description="Hồ sơ sẽ bị ẩn khỏi mọi danh sách của cán bộ và công dân (kể cả thông báo của hồ sơ). Tài liệu và lịch sử xử lý vẫn được lưu trữ."
      confirmLabel="Xóa hồ sơ"
      destructive
      trigger={
        <Button variant="destructive">
          <Trash2 />
          Xóa hồ sơ
        </Button>
      }
      onConfirm={async () => {
        await deleteAdminApplication(id);
        toast.success("Đã xóa hồ sơ.");
        // Bỏ cache chi tiết trước khi rời trang (không refetch ra 404), rồi làm mới danh sách và badge.
        queryClient.removeQueries({ queryKey: adminApplicationDetailKey(id) });
        router.push(`${ADMIN_HOME}/applications`);
        await queryClient.invalidateQueries({ queryKey: ADMIN_APPLICATIONS_QUERY_KEY });
      }}
    />
  );
}
