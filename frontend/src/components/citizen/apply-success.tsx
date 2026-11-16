import { CircleCheck } from "lucide-react";
import Link from "next/link";

import { buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { formatDateTimeMinute } from "@/lib/activity-logs";
import type { SubmittedApplication } from "@/lib/application-submit";
import { CITIZEN_PROFILE } from "@/lib/citizen-paths";

// Màn hình sau khi nộp hồ sơ thành công: mã hồ sơ nổi bật để công dân ghi nhớ / tra cứu.
export function ApplySuccess({ application, serviceName }: { application: SubmittedApplication; serviceName: string }) {
  return (
    <Card className="mx-auto w-full max-w-2xl">
      <CardHeader className="items-center text-center">
        <CircleCheck className="size-12 text-status-approved-foreground" aria-hidden />
        <CardTitle className="text-xl">Nộp hồ sơ thành công</CardTitle>
        <CardDescription>Hồ sơ &ldquo;{serviceName}&rdquo; của bạn đã được tiếp nhận.</CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col items-center gap-4 text-center">
        <div>
          <p className="text-muted-foreground text-sm">Mã hồ sơ</p>
          <p className="text-2xl font-semibold tracking-wide break-all" data-testid="application-code">
            {application.code}
          </p>
        </div>
        <dl className="grid w-full gap-3 text-sm sm:grid-cols-2">
          <div>
            <dt className="text-muted-foreground">Trạng thái</dt>
            <dd>{application.status_name}</dd>
          </div>
          <div>
            <dt className="text-muted-foreground">Thời gian nộp</dt>
            <dd>{formatDateTimeMinute(application.submitted_at)}</dd>
          </div>
        </dl>
        <p className="text-muted-foreground text-sm">
          Nếu bạn bật nhận thông báo qua email, một email xác nhận sẽ được gửi tới địa chỉ email của tài khoản.
        </p>
        <div className="flex flex-wrap justify-center gap-3">
          <Link href={CITIZEN_PROFILE} className={buttonVariants()}>
            Hồ sơ của tôi
          </Link>
          <Link href="/" className={buttonVariants({ variant: "outline" })}>
            Danh mục dịch vụ
          </Link>
        </div>
      </CardContent>
    </Card>
  );
}
