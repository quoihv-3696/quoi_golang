"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useCallback } from "react";

// Khớp package pagination của backend: size mặc định 20, tối đa 100; trang tối đa 100000.
export const DEFAULT_PAGE_SIZE = 20;
const MAX_PAGE_SIZE = 100;
const MAX_PAGE = 100_000;

type ParamValue = string | number | null | undefined;

// Trạng thái bảng (trang, cỡ trang, bộ lọc) nằm trên URL nên F5 / chia sẻ link vẫn giữ nguyên.
// Trang dùng hook này cần nằm trong <Suspense> vì useSearchParams.
export function useTableSearchParams() {
  const searchParams = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();

  const page = Math.min(positiveInt(searchParams.get("page"), 1), MAX_PAGE);
  const size = Math.min(positiveInt(searchParams.get("size"), DEFAULT_PAGE_SIZE), MAX_PAGE_SIZE);

  // Cập nhật nhiều tham số một lần; giá trị rỗng thì xóa khỏi URL. Đổi bộ lọc thì quay về trang 1.
  const setParams = useCallback(
    (patch: Record<string, ParamValue>) => {
      const next = new URLSearchParams(searchParams.toString());
      for (const [key, value] of Object.entries(patch)) {
        if (value === null || value === undefined || value === "") next.delete(key);
        else next.set(key, String(value));
      }
      if (!("page" in patch)) next.delete("page");
      const query = next.toString();
      router.replace(query ? `${pathname}?${query}` : pathname, { scroll: false });
    },
    [pathname, router, searchParams],
  );

  return {
    page,
    size,
    get: (key: string) => searchParams.get(key) ?? "",
    // Toàn bộ tham số hiện tại, dùng làm query key và query string khi gọi API danh sách. page / size lấy
    // giá trị đã chuẩn hóa (link ?size=500, ?page=0) để bảng và API hiểu giống nhau, API không trả 422.
    params: { ...Object.fromEntries(searchParams.entries()), page: String(page), size: String(size) },
    setParams,
  };
}

function positiveInt(raw: string | null, fallback: number): number {
  const n = Number(raw);
  return Number.isInteger(n) && n > 0 ? n : fallback;
}
