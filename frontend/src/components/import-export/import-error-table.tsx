import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { ImportRowError } from "@/lib/csv-import";

// Bảng lỗi theo dòng của file import (dòng tính theo file, header là dòng 1).
export function ImportErrorTable({ message, rows }: { message: string; rows: ImportRowError[] }) {
  return (
    <div className="flex flex-col gap-2" role="alert">
      <p className="text-destructive text-sm font-medium">{message}</p>
      <p className="text-muted-foreground text-xs">
        Chưa có dòng nào được ghi. Sửa tệp, lưu lại rồi chọn lại tệp để import.
      </p>
      <div className="max-h-96 overflow-auto rounded-md border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-20">Dòng</TableHead>
              <TableHead className="w-40">Cột</TableHead>
              <TableHead>Lỗi</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((r, i) => (
              <TableRow key={`${r.row}-${r.column}-${i}`}>
                <TableCell>{r.row ?? ""}</TableCell>
                <TableCell>{r.column ?? ""}</TableCell>
                <TableCell className="whitespace-normal">{r.message}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}
