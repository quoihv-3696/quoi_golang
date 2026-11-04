"use client";

import { useTableSearchParams } from "@/hooks/use-table-search-params";
import { type ApplicationTab, TAB_LABELS } from "@/lib/admin-applications";
import { cn } from "@/lib/utils";

// Tab của danh sách hồ sơ nằm trên URL (?tab=); đổi tab thì setParams tự xóa ?page= để về trang 1.
export function ApplicationsTabs({ tabs, current }: { tabs: readonly ApplicationTab[]; current: ApplicationTab }) {
  const { setParams } = useTableSearchParams();
  return (
    <div role="tablist" aria-label="Nhóm hồ sơ" className="flex gap-1 overflow-x-auto border-b">
      {tabs.map((tab) => {
        const active = tab === current;
        return (
          <button
            key={tab}
            type="button"
            role="tab"
            aria-selected={active}
            onClick={() => setParams({ tab })}
            className={cn(
              "-mb-px border-b-2 px-3 py-2 text-sm font-medium whitespace-nowrap transition-colors",
              active
                ? "border-primary text-foreground"
                : "text-muted-foreground hover:text-foreground border-transparent",
            )}
          >
            {TAB_LABELS[tab]}
          </button>
        );
      })}
    </div>
  );
}
