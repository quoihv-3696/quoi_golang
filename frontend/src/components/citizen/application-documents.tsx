"use client";

import { Download, Eye, FileText } from "lucide-react";
import { useState } from "react";

import { DocumentPreviewDialog } from "@/components/document-preview-dialog";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { formatSize } from "@/components/file-upload";
import { formatDateTimeMinute } from "@/lib/activity-logs";
import type { ApplicationDocument, ApplicationFormField } from "@/lib/citizen-applications";
import { type PreviewType, previewTypeOf } from "@/lib/document-preview";

type Group = { kind: NonNullable<ApplicationDocument["kind"]>; title: string };

const GROUPS: readonly Group[] = [
  { kind: "submission", title: "Giấy tờ đã nộp" },
  { kind: "supplement", title: "Tài liệu bổ sung" },
  { kind: "response", title: "Văn bản trả lời của cơ quan" },
];

const ACTION_CLASS =
  "text-primary flex shrink-0 items-center gap-1 text-xs font-medium underline-offset-4 hover:underline";

type Previewing = { id: number; type: PreviewType; fileName: string };

// Tài liệu của hồ sơ chia theo loại; giấy tờ đã nộp ghi kèm tên mục (nhãn trường tệp trong biểu mẫu lúc nộp).
// urlFor dựng liên kết tải: phía công dân và phía cán bộ dùng API khác nhau. PDF / ảnh bấm tên tệp hoặc "Xem" để xem
// trước trong popup, không phải tải về.
export function ApplicationDocuments({
  urlFor,
  documents,
  fields,
}: {
  urlFor: (docId: number) => string;
  documents: readonly ApplicationDocument[];
  fields: readonly ApplicationFormField[];
}) {
  const [previewing, setPreviewing] = useState<Previewing | null>(null);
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
              {group.items.map((doc) => {
                const fileName = doc.file_name ?? "";
                const { id } = doc;
                const type = previewTypeOf(doc.mime_type);
                const open = id !== undefined && type ? () => setPreviewing({ id, type, fileName }) : undefined;
                return (
                  <li key={doc.id} className="flex items-center gap-3 rounded-md border px-3 py-2 text-sm">
                    <FileText className="text-muted-foreground size-4 shrink-0" />
                    <span className="flex min-w-0 flex-1 flex-col">
                      {open ? (
                        <button
                          type="button"
                          onClick={open}
                          className="truncate text-left underline-offset-4 hover:underline"
                        >
                          {fileName}
                        </button>
                      ) : (
                        <span className="truncate">{fileName}</span>
                      )}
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
                    {open && (
                      <button type="button" onClick={open} aria-label={`Xem ${fileName}`} className={ACTION_CLASS}>
                        <Eye className="size-4" />
                        Xem
                      </button>
                    )}
                    {doc.id !== undefined && (
                      <a href={urlFor(doc.id)} download aria-label={`Tải ${fileName}`} className={ACTION_CLASS}>
                        <Download className="size-4" />
                        Tải xuống
                      </a>
                    )}
                  </li>
                );
              })}
            </ul>
          </section>
        ))}
      </CardContent>
      {previewing && (
        <DocumentPreviewDialog
          key={previewing.id}
          url={urlFor(previewing.id)}
          type={previewing.type}
          fileName={previewing.fileName}
          onClose={() => setPreviewing(null)}
        />
      )}
    </Card>
  );
}
