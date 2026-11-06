"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { toast } from "sonner";

import { CURRENT_ADMIN_QUERY_KEY } from "@/hooks/use-current-admin";
import { ApiError } from "@/lib/api-client";
import { downloadCsv } from "@/lib/csv-download";

// Tải CSV có trạng thái đang tải (khóa nút, chặn bấm hai lần) và toast lỗi. `pending` là khóa của lần tải đang chạy.
export function useCsvDownload() {
  const queryClient = useQueryClient();
  const [pending, setPending] = useState<string | null>(null);
  const busy = useRef(false);

  async function run(key: string, path: string, query = "", fallbackName?: string) {
    if (busy.current) return;
    busy.current = true;
    setPending(key);
    try {
      await downloadCsv(path, query, fallbackName);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Chưa tải được tệp, vui lòng thử lại.");
      // Hết phiên: làm mới tài khoản hiện tại để shell đưa về trang đăng nhập.
      if (err instanceof ApiError && err.status === 401) {
        void queryClient.invalidateQueries({ queryKey: CURRENT_ADMIN_QUERY_KEY });
      }
    } finally {
      busy.current = false;
      setPending(null);
    }
  }

  return { pending, run };
}
