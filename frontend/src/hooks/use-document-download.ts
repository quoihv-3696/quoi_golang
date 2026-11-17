"use client";

import { useRef, useState } from "react";
import { toast } from "sonner";

import type { AccessTokenManager } from "@/lib/access-token-manager";
import { downloadViaAuthFetch } from "@/lib/csv-download";

// Tải một tệp tài liệu qua fetch có Bearer: khóa mọi nút tải trong lúc một lần đang chạy (chặn bấm hai lần), toast khi lỗi.
// `pending` là id tài liệu đang tải.
export function useDocumentDownload(manager: AccessTokenManager) {
  const [pending, setPending] = useState<number | null>(null);
  const busy = useRef(false);

  async function download(docId: number, url: string, fallbackName: string) {
    if (busy.current) return;
    busy.current = true;
    setPending(docId);
    try {
      await downloadViaAuthFetch(manager, url, fallbackName || "tai-lieu");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Chưa tải được tệp, vui lòng thử lại.");
    } finally {
      busy.current = false;
      setPending(null);
    }
  }

  return { pending, download };
}
