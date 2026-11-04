import { Download, FileText } from "lucide-react";

import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { formatSize } from "@/components/file-upload";
import { formatDateTimeMinute } from "@/lib/activity-logs";
import type { ApplicationDocument, ApplicationFormField } from "@/lib/citizen-applications";

type Group = { kind: NonNullable<ApplicationDocument["kind"]>; title: string };

const GROUPS: readonly Group[] = [
  { kind: "submission", title: "Giấy tờ đã nộp" },
  { kind: "supplement", title: "Tài liệu bổ sung" },
  { kind: "response", title: "Văn bản trả lời của cơ quan" },
];

// Tài liệu của hồ sơ chia theo loại; giấy tờ đã nộp ghi kèm tên mục (nhãn trường tệp trong biểu mẫu lúc nộp).
// urlFor dựng liên kết tải: phía công dân và phía cán bộ dùng API khác nhau.
export function ApplicationDocuments({
  urlFor,
  documents,
  fields,
}: {
  urlFor: (docId: number) => string;
  documents: readonly ApplicationDocument[];
  fields: readonly ApplicationFormField[];
}) {
  const labelOf = (key: string | null | undefined) => fields.find((f) => f.key === key)?.label;
  const groups = GROUPS.map((g) => ({ ...g, items: documents.filter((d) => d.kind === g.kind) })).filter(
    (g) => g.items.length > 0,
  );
  if (groups.length === 0) return null;

  return (
    <Card>
      <CardHeader>
        <CardTitle>Tài liệu</CardTitle>
      </CardHeader>
      <CardContent className="flex flex-col gap-5">
        {groups.map((group) => (
          <section key={group.kind} className="flex flex-col gap-2">
            <h3 className="text-sm font-medium">{group.title}</h3>
            <ul className="flex flex-col gap-1.5">
              {group.items.map((doc) => (
                <li key={doc.id} className="flex items-center gap-2 rounded-md border px-3 py-2 text-sm">
                  <FileText className="text-muted-foreground size-4 shrink-0" />
                  <span className="flex min-w-0 flex-1 flex-col">
                    <span className="truncate">{doc.file_name}</span>
                    <span className="text-muted-foreground text-xs">
                      {[
                        group.kind === "submission" ? labelOf(doc.field_key) : undefined,
                        formatSize(doc.size_bytes ?? 0),
                        formatDateTimeMinute(doc.created_at),
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </span>
                  </span>
                  {doc.id !== undefined && (
                    <a
                      href={urlFor(doc.id)}
                      download
                      aria-label={`Tải ${doc.file_name}`}
                      className="text-primary flex shrink-0 items-center gap-1 text-xs font-medium underline-offset-4 hover:underline"
                    >
                      <Download className="size-4" />
                      Tải xuống
                    </a>
                  )}
                </li>
              ))}
            </ul>
          </section>
        ))}
      </CardContent>
    </Card>
  );
}
