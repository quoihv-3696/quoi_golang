"use client";

import { ExportPanel } from "@/components/import-export/export-panel";
import { ImportPanel } from "@/components/import-export/import-panel";
import { Skeleton } from "@/components/ui/skeleton";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useCurrentAdmin } from "@/hooks/use-current-admin";

// Import / Export: super admin có hai tab; manager chỉ xuất hồ sơ nên không có tab Import; staff không vào được.
export function ImportExportView() {
  const { data: admin } = useCurrentAdmin();
  if (!admin) return <Skeleton className="h-80 w-full" />;
  if (admin.role === "staff")
    return <p className="text-muted-foreground text-sm">Bạn không có quyền truy cập trang này.</p>;
  if (admin.role === "manager") return <ExportPanel role={admin.role} />;

  return (
    <Tabs defaultValue="export">
      <TabsList>
        <TabsTrigger value="export">Export</TabsTrigger>
        <TabsTrigger value="import">Import</TabsTrigger>
      </TabsList>
      <TabsContent value="export" className="pt-2">
        <ExportPanel role={admin.role} />
      </TabsContent>
      <TabsContent value="import" className="pt-2">
        <ImportPanel />
      </TabsContent>
    </Tabs>
  );
}
