import { StatusBadge } from "@/components/status-badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { formatDateTimeMinute } from "@/lib/activity-logs";
import type { AdminApplicationDetail } from "@/lib/admin-applications";
import { cn } from "@/lib/utils";

// Đầu trang chi tiết: mã, trạng thái, dịch vụ, phòng ban tiếp nhận, người đang giữ.
export function ApplicationHeader({ data }: { data: AdminApplicationDetail }) {
  const dept = data.service?.department;
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex flex-wrap items-center gap-3">
          <span className="font-mono text-lg">{data.code}</span>
          <StatusBadge status={data.status ?? ""} returned={!!data.returned_at} />
        </CardTitle>
      </CardHeader>
      <CardContent className="flex flex-col gap-1 text-sm">
        <p className="font-medium">{data.service?.name}</p>
        {dept?.name && <p className="text-muted-foreground">{dept.name}</p>}
        <p className="text-muted-foreground">Nộp lúc {formatDateTimeMinute(data.submitted_at)}</p>
        <p>
          <span className="text-muted-foreground">Đang giữ: </span>
          {data.assignee?.full_name ?? <span className="text-muted-foreground">Chưa có người giữ</span>}
        </p>
      </CardContent>
    </Card>
  );
}

export function CitizenCard({ citizen }: { citizen: AdminApplicationDetail["citizen"] }) {
  const items: [string, string | undefined][] = [
    ["Họ tên", citizen?.full_name],
    ["CCCD", citizen?.citizen_id_number],
    ["Số điện thoại", citizen?.phone],
    ["Email", citizen?.email],
  ];
  return (
    <Card>
      <CardHeader>
        <CardTitle>Người nộp hồ sơ</CardTitle>
      </CardHeader>
      <CardContent>
        <dl className="grid gap-x-6 gap-y-3 sm:grid-cols-2">
          {items.map(([label, value]) => (
            <div key={label} className="flex min-w-0 flex-col gap-0.5">
              <dt className="text-muted-foreground text-xs">{label}</dt>
              <dd className="text-sm break-words">{value || <span className="text-muted-foreground">—</span>}</dd>
            </div>
          ))}
        </dl>
      </CardContent>
    </Card>
  );
}

// Kết quả xử lý: duyệt hiện ghi chú kết quả, từ chối hiện lý do; đã trả kết quả thì ghi thời điểm.
export function ResultBlock({ data }: { data: AdminApplicationDetail }) {
  const approved = data.status === "approved";
  const rejected = data.status === "rejected";
  if (!approved && !rejected) return null;
  const text = approved ? data.result_note : data.rejection_reason;
  return (
    <Card
      className={cn(approved ? "border-emerald-300 dark:border-emerald-800" : "border-red-300 dark:border-red-800")}
    >
      <CardHeader>
        <CardTitle>{approved ? "Kết quả: Đã duyệt" : "Kết quả: Bị từ chối"}</CardTitle>
      </CardHeader>
      <CardContent className="flex flex-col gap-2 text-sm">
        {data.decided_at && (
          <p className="text-muted-foreground text-xs">Lúc {formatDateTimeMinute(data.decided_at)}</p>
        )}
        {text && (
          <p className="break-words whitespace-pre-line">
            {!approved && <span className="text-muted-foreground">Lý do: </span>}
            {text}
          </p>
        )}
        {data.returned_at && <p className="font-medium">Đã trả kết quả lúc {formatDateTimeMinute(data.returned_at)}</p>}
      </CardContent>
    </Card>
  );
}
