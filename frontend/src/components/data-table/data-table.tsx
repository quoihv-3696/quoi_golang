"use client";

import { Inbox } from "lucide-react";

import { DataTablePagination } from "@/components/data-table/data-table-pagination";
import { EmptyState } from "@/components/empty-state";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { ListMeta } from "@/lib/api-client";
import { cn } from "@/lib/utils";

export type DataTableColumn<T> = {
  id: string;
  header: React.ReactNode;
  cell: (row: T) => React.ReactNode;
  className?: string;
};

type DataTableProps<T> = {
  columns: readonly DataTableColumn<T>[];
  rows: readonly T[] | undefined;
  rowKey: (row: T) => string | number;
  // Meta từ API danh sách; có bản ghi thì hiện thanh phân trang (trang lưu ở URL ?page=).
  meta?: ListMeta;
  isLoading?: boolean;
  emptyMessage?: string;
  onRowClick?: (row: T) => void;
};

const SKELETON_ROWS = 5;

// Bảng dữ liệu phân trang phía server: lọc / sắp xếp do API làm, bảng chỉ hiển thị một trang.
export function DataTable<T>({
  columns,
  rows,
  rowKey,
  meta,
  isLoading,
  emptyMessage = "Không có dữ liệu.",
  onRowClick,
}: DataTableProps<T>) {
  return (
    <div className="flex flex-col gap-3">
      <div className="rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow>
              {columns.map((column) => (
                <TableHead key={column.id} className={column.className}>
                  {column.header}
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {isLoading
              ? Array.from({ length: SKELETON_ROWS }, (_, i) => (
                  <TableRow key={`skeleton-${i}`}>
                    {columns.map((column) => (
                      <TableCell key={column.id}>
                        <Skeleton className="h-4 w-full" />
                      </TableCell>
                    ))}
                  </TableRow>
                ))
              : rows?.map((row) => (
                  <TableRow
                    key={rowKey(row)}
                    onClick={onRowClick ? () => onRowClick(row) : undefined}
                    className={cn(onRowClick && "cursor-pointer")}
                  >
                    {columns.map((column) => (
                      <TableCell key={column.id} className={column.className}>
                        {column.cell(row)}
                      </TableCell>
                    ))}
                  </TableRow>
                ))}
            {!isLoading && !rows?.length && (
              <TableRow>
                <TableCell colSpan={columns.length}>
                  <EmptyState compact icon={Inbox} title={emptyMessage} />
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
      {meta && meta.total > 0 && <DataTablePagination meta={meta} />}
    </div>
  );
}
