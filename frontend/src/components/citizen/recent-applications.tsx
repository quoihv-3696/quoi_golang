import Link from "next/link";

import { StatusBadge } from "@/components/status-badge";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { formatDateTimeMinute } from "@/lib/activity-logs";
import { applicationPath, CITIZEN_APPLICATIONS } from "@/lib/citizen-paths";
import type { CitizenProfile } from "@/lib/citizen-profile";

// Card "Hồ sơ gần đây": tổng số hồ sơ và tối đa 5 hồ sơ nộp gần nhất (danh sách đầy đủ ở trang Hồ sơ của tôi).
export function RecentApplications({ profile }: { profile: CitizenProfile }) {
  const rows = profile.recent_applications ?? [];
  return (
    <Card>
      <CardHeader>
        <CardTitle>Hồ sơ gần đây</CardTitle>
        <CardDescription>Tổng số hồ sơ đã nộp: {profile.applications_count ?? 0}</CardDescription>
        <CardAction>
          <Link href={CITIZEN_APPLICATIONS} className="text-primary text-sm underline-offset-4 hover:underline">
            Xem tất cả
          </Link>
        </CardAction>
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
                  <TableCell className="font-mono text-xs">
                    {row.code ? (
                      <Link
                        href={applicationPath(row.code)}
                        className="text-primary underline-offset-4 hover:underline"
                      >
                        {row.code}
                      </Link>
                    ) : (
                      "—"
                    )}
                  </TableCell>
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
