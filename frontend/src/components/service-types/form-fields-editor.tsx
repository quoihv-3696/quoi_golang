"use client";

import { Plus } from "lucide-react";

import { FormFieldRow } from "@/components/service-types/form-fields-row";
import { type FieldRow, groupFieldErrors, MAX_FORM_FIELDS, newRow } from "@/components/service-types/form-fields-model";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

type FormFieldsEditorProps = {
  rows: FieldRow[];
  onChange: (rows: FieldRow[]) => void;
  // Lỗi 422 của API theo khóa "form_fields[i].attr"; hiện ngay dưới ô tương ứng.
  errors: Record<string, string>;
  readOnly: boolean;
};

// Editor trường thông tin dạng bảng: mỗi dòng một trường của form hồ sơ. Thứ tự dòng là thứ tự hiển thị cho công dân.
export function FormFieldsEditor({ rows, onChange, errors, readOnly }: FormFieldsEditorProps) {
  const grouped = groupFieldErrors(errors);
  const move = (index: number, delta: number) => {
    const next = [...rows];
    [next[index], next[index + delta]] = [next[index + delta], next[index]];
    onChange(next);
  };

  return (
    <section className="flex flex-col gap-3" aria-labelledby="form-fields-heading">
      <div className="flex items-center justify-between gap-2">
        <h3 id="form-fields-heading" className="text-lg font-semibold">
          Trường thông tin của hồ sơ ({rows.length}/{MAX_FORM_FIELDS})
        </h3>
        {!readOnly && (
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={rows.length >= MAX_FORM_FIELDS}
            onClick={() => onChange([...rows, newRow()])}
          >
            <Plus />
            Thêm trường
          </Button>
        )}
      </div>
      {grouped.general && (
        <p role="alert" className="text-destructive text-sm">
          {grouped.general}
        </p>
      )}
      <div className="overflow-x-auto rounded-lg border">
        <Table className="min-w-[72rem]">
          <TableHeader>
            <TableRow>
              <TableHead className="w-40">Khóa</TableHead>
              <TableHead className="w-48">Nhãn hiển thị</TableHead>
              <TableHead className="w-40">Loại</TableHead>
              <TableHead>Bắt buộc</TableHead>
              <TableHead>Bật</TableHead>
              <TableHead className="w-64">Ràng buộc</TableHead>
              <TableHead className="w-48">Gợi ý</TableHead>
              {!readOnly && <TableHead className="w-28" />}
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((row, i) => (
              <FormFieldRow
                key={row.uid}
                row={row}
                index={i}
                count={rows.length}
                errors={grouped.rows[i] ?? {}}
                readOnly={readOnly}
                onChange={(next) => onChange(rows.map((r, j) => (j === i ? next : r)))}
                onMove={(delta) => move(i, delta)}
                onRemove={() => onChange(rows.filter((_, j) => j !== i))}
              />
            ))}
            {rows.length === 0 && (
              <TableRow>
                <TableCell colSpan={8} className="text-muted-foreground h-20 text-center">
                  Dịch vụ chưa có trường thông tin nào.
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </section>
  );
}
