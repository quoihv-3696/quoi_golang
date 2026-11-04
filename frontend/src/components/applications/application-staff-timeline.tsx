import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { formatDateTimeMinute } from "@/lib/activity-logs";
import type { AdminApplicationEvent } from "@/lib/admin-applications";

const ACTION_LABELS: Record<NonNullable<AdminApplicationEvent["action"]>, string> = {
  submit: "Công dân nộp hồ sơ",
  forward: "Chuyển xử lý",
  request_supplement: "Yêu cầu bổ sung",
  supplement: "Công dân nộp bổ sung",
  approve: "Duyệt hồ sơ",
  reject: "Từ chối hồ sơ",
  return_result: "Trả kết quả",
  upload_response: "Gửi văn bản trả lời",
};

// Tiến trình đầy đủ cho cán bộ, cũ nhất trước (API đã sắp sẵn): ai làm, chuyển cho ai, ghi chú (kể cả ghi chú nội bộ).
export function ApplicationStaffTimeline({ events }: { events: readonly AdminApplicationEvent[] }) {
  if (events.length === 0) return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Tiến trình xử lý</CardTitle>
      </CardHeader>
      <CardContent>
        <ol className="border-border relative ml-2 flex flex-col gap-5 border-l pl-5">
          {events.map((event, i) => {
            const actor = event.actor?.full_name;
            const recipient = event.recipient?.full_name;
            return (
              <li key={`${event.created_at}-${i}`} className="relative">
                <span
                  aria-hidden
                  className="bg-primary ring-background absolute top-1.5 -left-[1.6rem] size-2.5 rounded-full ring-4"
                />
                <p className="text-sm font-medium">{(event.action && ACTION_LABELS[event.action]) ?? event.action}</p>
                {(actor || recipient) && (
                  <p className="text-sm break-words">
                    {/* Không có người thao tác = công dân (nộp hồ sơ tự giao cho cán bộ). */}
                    {actor ? `${actor}${recipient ? ` → ${recipient}` : ""}` : `Giao cho ${recipient}`}
                  </p>
                )}
                <time className="text-muted-foreground text-xs" dateTime={event.created_at}>
                  {formatDateTimeMinute(event.created_at)}
                </time>
                {event.note && (
                  <p className="text-muted-foreground mt-1 text-sm break-words whitespace-pre-line">{event.note}</p>
                )}
              </li>
            );
          })}
        </ol>
      </CardContent>
    </Card>
  );
}
