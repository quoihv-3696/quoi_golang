import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { formatDate } from "@/lib/activity-logs";
import type { ApplicationFormField } from "@/lib/citizen-applications";

const DATE_ONLY = /^\d{4}-\d{2}-\d{2}$/;

// Giá trị hiển thị theo kiểu trường của biểu mẫu lúc nộp (snapshot): checkbox Có / Không, ngày dd/MM/yyyy, còn lại
// là chuỗi; trống thì "—" (do nơi hiển thị xử lý).
export function formatFieldValue(field: ApplicationFormField, value: unknown): string {
  if (field.type === "checkbox") return value === true ? "Có" : value === false ? "Không" : "";
  if (value === undefined || value === null) return "";
  if (Array.isArray(value)) return value.map(String).join(", ");
  const text = String(value).trim();
  return field.type === "date" && DATE_ONLY.test(text) ? formatDate(text) : text;
}

// Thông tin đã khai: dựng theo nhãn và kiểu của biểu mẫu lúc nộp; trường tệp hiện ở mục tài liệu nên bỏ qua.
export function ApplicationFormData({
  fields,
  data,
}: {
  fields: readonly ApplicationFormField[];
  data: Record<string, unknown>;
}) {
  const shown = fields.filter((f) => f.type !== "file" && f.key);
  if (shown.length === 0) return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Thông tin đã khai</CardTitle>
      </CardHeader>
      <CardContent>
        <dl className="grid gap-x-6 gap-y-3 sm:grid-cols-2">
          {shown.map((field) => {
            const text = formatFieldValue(field, data[field.key ?? ""]);
            return (
              <div key={field.key} className="flex min-w-0 flex-col gap-0.5">
                <dt className="text-muted-foreground text-xs">{field.label}</dt>
                <dd className="text-sm break-words whitespace-pre-line">
                  {text || <span className="text-muted-foreground">—</span>}
                </dd>
              </div>
            );
          })}
        </dl>
      </CardContent>
    </Card>
  );
}
