// Danh sách "nhãn: giá trị" của trang chi tiết; giá trị rỗng hiện dấu gạch.
export function InfoList({ items }: { items: readonly [label: string, value: React.ReactNode][] }) {
  return (
    <dl className="grid gap-x-6 gap-y-3 rounded-lg border p-4 sm:grid-cols-2 lg:grid-cols-3">
      {items.map(([label, value]) => (
        <div key={label} className="flex min-w-0 flex-col gap-0.5">
          <dt className="text-muted-foreground text-xs">{label}</dt>
          <dd className="text-sm break-words">
            {value === undefined || value === null || value === "" ? (
              <span className="text-muted-foreground">—</span>
            ) : (
              value
            )}
          </dd>
        </div>
      ))}
    </dl>
  );
}
