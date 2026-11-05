"use client";

import { Download, Loader2 } from "lucide-react";
import Link from "next/link";

import { useCsvDownload } from "@/components/import-export/use-csv-download";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { ADMIN_APPLICATIONS } from "@/lib/admin-paths";
import type { StaffRole } from "@/lib/admin-roles";
import { EXPORT_PATHS } from "@/lib/csv-download";

type ExportItem = { key: keyof typeof EXPORT_PATHS; title: string; description: string; query?: string };

const SUPER_ADMIN_ITEMS: ExportItem[] = [
  { key: "citizens", title: "Công dân", description: "Toàn bộ công dân, không gồm mật khẩu." },
  { key: "staff", title: "Cán bộ", description: "Toàn bộ cán bộ, không gồm mật khẩu." },
  { key: "departments", title: "Phòng ban", description: "Toàn bộ phòng ban." },
  { key: "serviceTypes", title: "Dịch vụ", description: "Toàn bộ dịch vụ." },
];

const APPLICATIONS_ITEM: ExportItem = {
  key: "applications",
  title: "Hồ sơ",
  description: "Toàn bộ hồ sơ trong phạm vi của bạn (tab Tất cả, không lọc).",
  query: "?tab=all",
};

// Tab Export: super admin xuất cả 5 loại; manager chỉ xuất hồ sơ trong phạm vi phòng ban của mình.
export function ExportPanel({ role }: { role: StaffRole }) {
  const { pending, run } = useCsvDownload();
  const items = role === "super_admin" ? [...SUPER_ADMIN_ITEMS, APPLICATIONS_ITEM] : [APPLICATIONS_ITEM];

  return (
    <div className="flex flex-col gap-4">
      <p className="text-muted-foreground text-sm">
        Tệp CSV mở được bằng Excel; CCCD và số điện thoại giữ nguyên số 0 ở đầu.
      </p>
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {items.map((item) => (
          <Card key={item.key}>
            <CardHeader>
              <CardTitle>{item.title}</CardTitle>
              <CardDescription>{item.description}</CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-3">
              <Button
                className="w-full sm:w-fit"
                disabled={pending !== null}
                onClick={() => run(item.key, EXPORT_PATHS[item.key], item.query, `${item.key}.csv`)}
              >
                {pending === item.key ? <Loader2 className="animate-spin" /> : <Download />}
                {pending === item.key ? "Đang tải…" : `Export ${item.title.toLowerCase()}`}
              </Button>
              {item.key === "applications" && (
                <p className="text-muted-foreground text-xs">
                  Muốn lọc theo trạng thái, dịch vụ hoặc ngày nộp thì dùng nút Export CSV ở{" "}
                  <Link href={ADMIN_APPLICATIONS} className="text-foreground underline">
                    trang Hồ sơ
                  </Link>
                  .
                </p>
              )}
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  );
}
