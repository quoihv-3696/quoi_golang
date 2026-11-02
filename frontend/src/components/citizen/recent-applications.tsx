import { StatusBadge } from "@/components/status-badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { formatDateTimeMinute } from "@/lib/activity-logs";
import type { CitizenProfile } from "@/lib/citizen-profile";

// Card "Hồ sơ gần đây": tổng số hồ sơ và tối đa 5 hồ sơ nộp gần nhất (danh sách đầy đủ có ở phase 14).
export function RecentApplications({ profile }: { profile: CitizenProfile }) {
  const rows = profile.recent_applications ?? [];
  return (
    <Card>
      <CardHeader>
        <CardTitle>Hồ sơ gần đây</CardTitle>
        <CardDescription>Tổng số hồ sơ đã nộp: {profile.applications_count ?? 0}</CardDescription>
      </CardHeader>
      <CardContent>
        {rows.length === 0 ? (
          <p className="text-muted-foreground text-sm">Bạn chưa nộp hồ sơ nào.</p>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Mã hồ sơ</TableHead>
                <TableHead>Dịch vụ</TableHead>
                <TableHead>Ngày nộp</TableHead>
                <TableHead>Trạng thái</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((row) => (
                <TableRow key={row.id}>
                  <TableCell className="font-mono text-xs">{row.code}</TableCell>
                  <TableCell className="whitespace-normal">{row.service_name}</TableCell>
                  <TableCell className="whitespace-nowrap">{formatDateTimeMinute(row.submitted_at)}</TableCell>
                  <TableCell>
                    <StatusBadge status={row.status ?? ""} returned={!!row.returned_at} />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  );
}
