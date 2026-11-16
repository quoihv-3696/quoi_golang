import type { UseQueryResult } from "@tanstack/react-query";
import { useEffect, useRef } from "react";

import type { AdminApplicationDetail } from "@/lib/admin-applications";

// Duyệt / từ chối xong, backend gửi email nền rồi mới ghi returned_at. Hồ sơ đã quyết định mà chưa trả kết quả thì
// tải lại chi tiết mỗi 2 giây, tối đa 5 lần (khoảng 10 giây), dừng khi đã trả hoặc khi rời trang (cleanup hủy hẹn giờ).
const POLL_MS = 2_000;
const MAX_POLLS = 5;

export function useAutoReturnRefresh(
  query: Pick<UseQueryResult<AdminApplicationDetail>, "data" | "refetch" | "dataUpdatedAt">,
) {
  const { data, refetch, dataUpdatedAt } = query;
  const polls = useRef(0);
  const decidedNotReturned = (data?.status === "approved" || data?.status === "rejected") && !data.returned_at;

  useEffect(() => {
    if (!decidedNotReturned) {
      polls.current = 0;
      return;
    }
    if (polls.current >= MAX_POLLS) return;
    const timer = setTimeout(() => {
      polls.current += 1;
      void refetch();
    }, POLL_MS);
    return () => clearTimeout(timer);
  }, [decidedNotReturned, dataUpdatedAt, refetch]);
}
