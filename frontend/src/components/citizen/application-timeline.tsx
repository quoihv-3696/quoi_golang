import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { formatDateTimeMinute } from "@/lib/activity-logs";
import type { ApplicationEvent } from "@/lib/citizen-applications";

const ACTION_LABELS: Record<NonNullable<ApplicationEvent["action"]>, string> = {
  submit: "Nộp hồ sơ",
  forward: "Hồ sơ được chuyển xử lý",
  request_supplement: "Yêu cầu bổ sung",
  supplement: "Bạn đã nộp bổ sung",
  approve: "Đã duyệt",
  reject: "Bị từ chối",
  return_result: "Trả kết quả",
  upload_response: "Cơ quan gửi văn bản trả lời",
};

// Tiến trình xử lý, cũ nhất trước (API đã sắp sẵn); không hiện tên cán bộ, chỉ ghi chú khi có.
export function ApplicationTimeline({ events }: { events: readonly ApplicationEvent[] }) {
  if (events.length === 0) return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Tiến trình xử lý</CardTitle>
      </CardHeader>
      <CardContent>
        <ol className="border-border relative ml-2 flex flex-col gap-5 border-l pl-5">
          {events.map((event, i) => (
            <li key={`${event.created_at}-${i}`} className="relative">
              <span
                aria-hidden
                className="bg-primary ring-background absolute top-1.5 -left-[1.6rem] size-2.5 rounded-full ring-4"
              />
              <p className="text-sm font-medium">{(event.action && ACTION_LABELS[event.action]) ?? event.action}</p>
              <time className="text-muted-foreground text-xs" dateTime={event.created_at}>
                {formatDateTimeMinute(event.created_at)}
              </time>
              {event.note && (
                <p className="text-muted-foreground mt-1 text-sm break-words whitespace-pre-line">{event.note}</p>
              )}
            </li>
          ))}
        </ol>
      </CardContent>
    </Card>
  );
}
