import { useQueryClient } from "@tanstack/react-query";
import type { FieldValues, Path, UseFormReturn } from "react-hook-form";
import { toast } from "sonner";

import {
  ADMIN_APPLICATIONS_QUERY_KEY,
  adminApplicationDetailKey,
  type AdminApplicationDetail,
} from "@/lib/admin-applications";
import { ApiError } from "@/lib/api-client";

// Kết quả chung của mọi thao tác: thành công thì đặt chi tiết mới vào cache (trang đổi ngay, không tải lại) và làm
// mới danh sách + badge; thất bại thì gắn lỗi 422 vào đúng ô, còn 403 / 404 / 409 thì tải lại hồ sơ vì trạng thái đã đổi (fail trả true: nơi gọi nên đóng dialog).
// fieldMap: tên trường của API -> tên ô trong form (file_N được gộp vào "files").
export function useApplicationActionResult(id: number) {
  const queryClient = useQueryClient();
  const detailKey = adminApplicationDetailKey(id);

  function succeed(detail: AdminApplicationDetail, message: string) {
    queryClient.setQueryData(detailKey, detail);
    toast.success(message);
    // Danh sách + badge nằm dưới ADMIN_APPLICATIONS_QUERY_KEY; chi tiết vừa đặt xong là bản mới nhất nên bỏ qua.
    void queryClient.invalidateQueries({
      queryKey: ADMIN_APPLICATIONS_QUERY_KEY,
      predicate: (query) => query.queryKey[2] !== "detail",
    });
  }

  function fail<T extends FieldValues>(err: unknown, form: UseFormReturn<T>, fieldMap: Record<string, Path<T>>) {
    if (!(err instanceof ApiError)) {
      toast.error("Có lỗi xảy ra, vui lòng thử lại.");
      return false;
    }
    if (err.status === 403 || err.status === 404 || err.status === 409) {
      toast.error(err.message);
      void queryClient.invalidateQueries({ queryKey: detailKey });
      return true;
    }
    const errors = new Map<Path<T>, string>();
    for (const [name, message] of Object.entries(err.fields)) {
      const target = fieldMap[/^file_\d+$/.test(name) ? "files" : name];
      if (target && !errors.has(target)) errors.set(target, message);
    }
    [...errors].forEach(([name, message], i) => form.setError(name, { message }, { shouldFocus: i === 0 }));
    toast.error(errors.size > 0 && err.status === 422 ? "Vui lòng kiểm tra lại các ô báo lỗi." : err.message);
    return false;
  }

  return { succeed, fail };
}
