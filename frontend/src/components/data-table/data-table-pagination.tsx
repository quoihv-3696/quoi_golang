"use client";

import { ChevronLeft, ChevronRight } from "lucide-react";

import { Button } from "@/components/ui/button";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import type { ListMeta } from "@/lib/api-client";

// disabled khóa cả hai nút, vd. khi danh sách còn hiện dữ liệu của trang / bộ lọc trước (keepPreviousData) trong lúc
// tải: meta lúc này là của lần trước nên số trang chưa đúng.
export function DataTablePagination({ meta, disabled = false }: { meta: ListMeta; disabled?: boolean }) {
  const { setParams } = useTableSearchParams();
  const totalPages = Math.max(1, Math.ceil(meta.total / meta.size));
  const from = meta.total === 0 ? 0 : (meta.page - 1) * meta.size + 1;
  const to = Math.min(meta.page * meta.size, meta.total);

  return (
    <div className="flex items-center justify-between gap-2 text-sm">
      <p className="text-muted-foreground">
        {from}–{to} / {meta.total} bản ghi
      </p>
      <div className="flex items-center gap-2">
        <Button
          variant="outline"
          size="sm"
          disabled={disabled || meta.page <= 1}
          onClick={() => setParams({ page: meta.page - 1 })}
        >
          <ChevronLeft />
          Trước
        </Button>
        <span className="tabular-nums">
          Trang {meta.page} / {totalPages}
        </span>
        <Button
          variant="outline"
          size="sm"
          disabled={disabled || meta.page >= totalPages}
          onClick={() => setParams({ page: meta.page + 1 })}
        >
          Sau
          <ChevronRight />
        </Button>
      </div>
    </div>
  );
}
