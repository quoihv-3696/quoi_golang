"use client";

import { Download, Loader2 } from "lucide-react";

import { useCsvDownload } from "@/components/import-export/use-csv-download";
import { Button } from "@/components/ui/button";
import type { StaffRole } from "@/lib/admin-roles";
import { applicationsExportQuery, EXPORT_PATHS } from "@/lib/csv-download";

// "Export CSV" ở danh sách hồ sơ: xuất đúng tab và bộ lọc đang hiện trên URL (manager / super admin).
export function ExportApplicationsButton({ params, role }: { params: Record<string, string>; role: StaffRole }) {
  const { pending, run } = useCsvDownload();
  return (
    <Button
      variant="outline"
      disabled={pending !== null}
      onClick={() =>
        run("applications", EXPORT_PATHS.applications, applicationsExportQuery(params, role), "applications.csv")
      }
    >
      {pending ? <Loader2 className="animate-spin" /> : <Download />}
      Export CSV
    </Button>
  );
}
