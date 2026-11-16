import { LayoutGrid, Layers, type LucideIcon } from "lucide-react";

import type { ServiceCategory } from "@/lib/service-catalog";
import { cn } from "@/lib/utils";

type ServiceCategoryCardsProps = {
  categories: ServiceCategory[];
  // Id nhóm đang chọn dạng chuỗi (từ URL); "" = tất cả.
  selected: string;
  onSelect: (categoryId: number | null) => void;
};

function CategoryCard({
  title,
  description,
  pressed,
  icon: Icon,
  onClick,
}: {
  title: string;
  description?: string | null;
  pressed: boolean;
  icon: LucideIcon;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      onClick={onClick}
      className={cn(
        "focus-visible:ring-ring flex h-full flex-col items-start gap-1.5 rounded-xl border p-3 text-left transition-colors outline-none focus-visible:ring-2",
        pressed
          ? "border-primary bg-primary-soft text-primary-soft-foreground"
          : "bg-card hover:border-primary-border hover:bg-primary-soft/50",
      )}
    >
      <span className="flex items-center gap-2 text-sm font-medium">
        <Icon className="size-4 shrink-0" aria-hidden />
        {title}
      </span>
      {description && <span className="text-muted-foreground line-clamp-2 text-xs">{description}</span>}
    </button>
  );
}

// Thẻ chọn nhóm dịch vụ ("Tất cả" + từng nhóm); chọn một thẻ ghi ?category_id= (do nơi dùng xử lý qua onSelect).
export function ServiceCategoryCards({ categories, selected, onSelect }: ServiceCategoryCardsProps) {
  return (
    <div
      className="grid grid-cols-2 gap-3 md:grid-cols-3 lg:grid-cols-4"
      role="group"
      aria-label="Lọc theo nhóm dịch vụ"
    >
      <CategoryCard
        title="Tất cả"
        description="Mọi nhóm dịch vụ công"
        icon={LayoutGrid}
        pressed={selected === ""}
        onClick={() => onSelect(null)}
      />
      {categories.map((category) => (
        <CategoryCard
          key={category.id}
          title={category.name}
          description={category.description}
          icon={Layers}
          pressed={selected === String(category.id)}
          onClick={() => onSelect(category.id)}
        />
      ))}
    </div>
  );
}
