"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft } from "lucide-react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";

import { ApplicationDocuments } from "@/components/citizen/application-documents";
import { ApplicationFormData } from "@/components/citizen/application-form-data";
import { ApplicationTimeline } from "@/components/citizen/application-timeline";
import { LoadError } from "@/components/citizen/load-error";
import { SupplementForm } from "@/components/citizen/supplement-form";
import { StatusBadge } from "@/components/status-badge";
import { buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { useIsSessionExpired } from "@/hooks/use-session-expired";
import { useRequireCitizen } from "@/hooks/use-require-citizen";
import { formatDateTimeMinute } from "@/lib/activity-logs";
import {
  type ApplicationDetail,
  applicationDetailKey,
  applicationListsKey,
  documentDownloadUrl,
  fetchMyApplication,
} from "@/lib/citizen-applications";
import { applicationPath, CITIZEN_APPLICATIONS, CITIZEN_PASSWORD } from "@/lib/citizen-paths";
import { CITIZEN_PROFILE_QUERY_PREFIX } from "@/lib/citizen-profile";
import { citizenTokens } from "@/lib/citizen-session";
import { cn } from "@/lib/utils";

// Chu kỳ tự tải lại chi tiết (chỉ khi tab đang hiện) để thấy cán bộ đổi trạng thái.
const REFETCH_MS = 30_000;

function decodeCode(raw: string | string[] | undefined): string {
  const value = Array.isArray(raw) ? raw[0] : (raw ?? "");
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}

// Chi tiết một hồ sơ của công dân: khách về đăng nhập (?next= quay lại đúng hồ sơ), tài khoản phải đổi mật khẩu sang
// trang đổi mật khẩu trước khi gọi API.
export function ApplicationDetailView() {
  const code = decodeCode(useParams<{ code: string }>().code);
  // keepOnSessionExpired: phiên hết hạn giữa lúc nhập bổ sung thì giữ nguyên trang (và form), hộp thoại đăng nhập lại ở layout.
  const { citizen, guest, error, refetch } = useRequireCitizen(applicationPath(code), {
    requirePasswordChanged: true,
    keepOnSessionExpired: true,
  });

  if (citizen) {
    return <DetailContent key={citizen.id} citizenId={citizen.id} code={code} />;
  }
  if (error && !guest) return <LoadError message={error.message} onRetry={() => void refetch()} />;
  return <Skeleton className="h-80 w-full" />;
}

function BackLink() {
  return (
    <Link href={CITIZEN_APPLICATIONS} className={cn(buttonVariants({ variant: "ghost", size: "sm" }), "self-start")}>
      <ArrowLeft />
      Hồ sơ của tôi
    </Link>
  );
}

function DetailContent({ citizenId, code }: { citizenId: number; code: string }) {
  const expired = useIsSessionExpired();
  const router = useRouter();
  const queryClient = useQueryClient();
  const key = applicationDetailKey(citizenId, code);
  const query = useQuery({
    queryKey: key,
    queryFn: () => fetchMyApplication(code),
    retry: false,
    // Hết phiên: dừng gọi (kể cả refetchInterval / lấy lại focus) tới khi đăng nhập lại.
    enabled: !expired,
    refetchInterval: REFETCH_MS, // mặc định không chạy khi tab ẩn
    refetchOnWindowFocus: "always",
  });
  const data = query.data;

  // Nộp bổ sung xong: hủy lần tải lại đang chạy (đọc trước khi nộp, về sau sẽ ghi đè chi tiết mới) rồi mới đặt chi tiết
  // mới; danh sách và "Hồ sơ gần đây" ở trang hồ sơ cũng đổi trạng thái nên tải lại.
  async function showSupplemented(detail: ApplicationDetail) {
    await queryClient.cancelQueries({ queryKey: key });
    queryClient.setQueryData(key, detail);
    void queryClient.invalidateQueries({ queryKey: applicationListsKey(citizenId) });
    void queryClient.invalidateQueries({ queryKey: CITIZEN_PROFILE_QUERY_PREFIX });
  }

  if (query.isLoading) return <Skeleton className="h-80 w-full" />;
  if (!data) {
    // 404: hồ sơ không tồn tại hoặc của người khác (API không phân biệt).
    const notFound = (query.error as { status?: number } | null)?.status === 404;
    return (
      <div className="mx-auto flex w-full max-w-3xl flex-col gap-4">
        <BackLink />
        {notFound ? (
          <p className="text-muted-foreground rounded-xl border border-dashed p-8 text-center text-sm">
            Không tìm thấy hồ sơ <span className="text-foreground font-medium">{code}</span>. Hồ sơ không tồn tại hoặc
            không thuộc tài khoản của bạn.
          </p>
        ) : (
          <LoadError message={query.error?.message ?? "Không tải được hồ sơ."} onRetry={() => void query.refetch()} />
        )}
      </div>
    );
  }

  return (
    <div className="mx-auto flex w-full max-w-3xl flex-col gap-6">
      <BackLink />
      <Header data={data} />
      <ResultBlock data={data} />
      {data.allowed_actions?.includes("supplement") && (
        <SupplementForm
          code={code}
          onSubmitted={(detail) => void showSupplemented(detail)}
          onStale={() => void query.refetch()}
          onPasswordRequired={() => router.replace(CITIZEN_PASSWORD)}
        />
      )}
      <ApplicationTimeline events={data.timeline ?? []} />
      <ApplicationFormData fields={data.form_fields ?? []} data={data.form_data ?? {}} />
      <ApplicationDocuments
        manager={citizenTokens}
        urlFor={(docId) => documentDownloadUrl(code, docId)}
        documents={data.documents ?? []}
        fields={data.form_fields ?? []}
      />
    </div>
  );
}

function Header({ data }: { data: ApplicationDetail }) {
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
        {dept?.name && (
          <p className="text-muted-foreground">
            {dept.name}
            {dept.address ? ` — ${dept.address}` : ""}
          </p>
        )}
        <p className="text-muted-foreground">Nộp lúc {formatDateTimeMinute(data.submitted_at)}</p>
      </CardContent>
    </Card>
  );
}

// Kết quả xử lý: duyệt hiện ghi chú kết quả, từ chối hiện lý do; đã trả kết quả thì ghi thời điểm.
function ResultBlock({ data }: { data: ApplicationDetail }) {
  const approved = data.status === "approved";
  const rejected = data.status === "rejected";
  if (!approved && !rejected) return null;
  const text = approved ? data.result_note : data.rejection_reason;
  return (
    <Card className={cn(approved ? "border-status-approved-border" : "border-status-rejected-border")}>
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
