"use client";

import { Pencil, Plus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { CategoryDeleteButton } from "@/components/service-types/category-delete-button";
import { CategoryFormDialog } from "@/components/service-types/category-form-dialog";
import { useRefreshCategories } from "@/components/service-types/use-refresh-categories";
import { newServicePath } from "@/components/service-types/service-type-paths";
import { ADMIN_SERVICE_TYPES } from "@/lib/admin-paths";
import { Button, buttonVariants } from "@/components/ui/button";
import type { ServiceCategory } from "@/lib/service-categories";

// Thông tin nhóm + nút của super admin (sửa nhóm, xóa nhóm, thêm dịch vụ vào nhóm); manager chỉ xem.
export function ServiceCategoryHeader({ category, canEdit }: { category: ServiceCategory; canEdit: boolean }) {
  const router = useRouter();
  const refresh = useRefreshCategories();
  const [editing, setEditing] = useState(false);

  return (
    <div className="flex flex-wrap items-start justify-between gap-3">
      <div className="flex min-w-0 flex-col gap-1">
        <h2 className="text-xl font-semibold">
          {category.name} <span className="text-muted-foreground font-normal">({category.code})</span>
        </h2>
        {category.description && <p className="text-muted-foreground text-sm">{category.description}</p>}
        <p className="text-muted-foreground text-xs">Thứ tự hiển thị: {category.sort_order}</p>
      </div>
      {canEdit && (
        <div className="flex flex-wrap gap-2">
          <Link href={newServicePath(category.id ?? 0)} className={buttonVariants()}>
            <Plus />
            Thêm dịch vụ
          </Link>
          <Button variant="outline" onClick={() => setEditing(true)}>
            <Pencil />
            Sửa nhóm
          </Button>
          <CategoryDeleteButton
            category={category}
            onDeleted={async () => {
              router.push(ADMIN_SERVICE_TYPES);
              await refresh();
            }}
          />
          <CategoryFormDialog category={category} open={editing} onOpenChange={setEditing} onDone={refresh} />
        </div>
      )}
    </div>
  );
}
