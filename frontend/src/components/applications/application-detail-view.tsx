"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft } from "lucide-react";
import Link from "next/link";
import { useEffect, useRef } from "react";

import { ApplicationActionBar } from "@/components/applications/actions/application-action-bar";
import { ApplicationHeader, CitizenCard, ResultBlock } from "@/components/applications/application-detail-parts";
import { ApplicationStaffTimeline } from "@/components/applications/application-staff-timeline";
import { DeleteApplicationButton } from "@/components/applications/delete-application-button";
import { ApplicationChatPanel } from "@/components/chat/application-chat-panel";
import { ApplicationDocuments } from "@/components/citizen/application-documents";
import { ApplicationFormData } from "@/components/citizen/application-form-data";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useAutoReturnRefresh } from "@/hooks/use-auto-return-refresh";
import { useCurrentAdmin } from "@/hooks/use-current-admin";
import {
  ADMIN_APPLICATIONS_QUERY_KEY,
  adminApplicationDetailKey,
  adminDocumentUrl,
  fetchAdminApplication,
  markApplicationSeen,
} from "@/lib/admin-applications";
import { ADMIN_APPLICATIONS } from "@/lib/admin-paths";
import { adminTokens, ApiError } from "@/lib/api-client";

// Chu kỳ tự tải lại chi tiết (chỉ khi tab đang hiện) để thấy hồ sơ đổi trạng thái / người giữ.
const REFETCH_MS = 20_000;

function BackLink() {
  return (
    <Link
      href={ADMIN_APPLICATIONS}
      className={buttonVariants({ variant: "ghost", size: "sm", className: "self-start" })}
    >
      <ArrowLeft />
      Danh sách hồ sơ
    </Link>
  );
}

// Chi tiết hồ sơ phía cán bộ. Hồ sơ ngoài phạm vi hoặc không có đều là 404 (API không phân biệt).
export function AdminApplicationDetailView({ id }: { id: number }) {
  const { data: admin } = useCurrentAdmin();
  const queryClient = useQueryClient();
  const valid = Number.isInteger(id) && id > 0;
  const query = useQuery({
    queryKey: adminApplicationDetailKey(id),
    queryFn: () => fetchAdminApplication(id),
    enabled: valid,
    retry: false,
    refetchInterval: REFETCH_MS, // mặc định không chạy khi tab ẩn
    refetchOnWindowFocus: "always",
  });
  const data = query.data;
  useAutoReturnRefresh(query);

  // Mở hồ sơ mới thì báo "đã xem" đúng một lần rồi làm mới danh sách và badge. Lỗi thì thả cờ để lần tải lại sau
  // (20 giây) thử lại, không báo toast vì người dùng không làm gì sai. Hết "mới" thì cũng thả cờ: hồ sơ thành mới lại
  // khi trang đang mở (công dân nộp bổ sung) thì báo đã xem lần nữa.
  const seenSent = useRef<number | null>(null);
  const isNew = data?.is_new === true;
  useEffect(() => {
    if (!isNew) {
      seenSent.current = null;
      return;
    }
    if (seenSent.current === id) return;
    seenSent.current = id;
    markApplicationSeen(id)
      .then(() => queryClient.invalidateQueries({ queryKey: ADMIN_APPLICATIONS_QUERY_KEY }))
      .catch(() => {
        seenSent.current = null;
      });
  }, [isNew, id, queryClient]);

  if (query.isLoading || (valid && !admin)) return <Skeleton className="h-80 w-full" />;
  if (!data) {
    const notFound = !valid || (query.error instanceof ApiError && query.error.status === 404);
    return (
      <div className="flex max-w-3xl flex-col gap-4">
        <BackLink />
        {notFound ? (
          <p className="text-muted-foreground rounded-xl border border-dashed p-8 text-center text-sm">
            Không tìm thấy hồ sơ. Hồ sơ không tồn tại hoặc nằm ngoài phạm vi của bạn.
          </p>
        ) : (
          <div className="flex flex-col items-start gap-2">
            <p className="text-destructive text-sm">{query.error?.message ?? "Không tải được hồ sơ."}</p>
            <Button variant="outline" onClick={() => void query.refetch()}>
              Thử lại
            </Button>
          </div>
        )}
      </div>
    );
  }

  const canDelete = admin?.role === "super_admin" && !!data.returned_at;
  const readOnly = (data.allowed_actions ?? []).length === 0;

  return (
    <div className="mx-auto flex w-full max-w-4xl flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <BackLink />
        {canDelete && <DeleteApplicationButton id={id} code={data.code ?? ""} />}
      </div>
      <ApplicationHeader data={data} />
      {readOnly && (
        <p className="text-muted-foreground rounded-lg border border-dashed px-4 py-3 text-sm" role="note">
          Bạn chỉ có quyền xem hồ sơ này, không thể thao tác.
        </p>
      )}
      <ApplicationActionBar id={id} assigneeId={data.assignee?.id} allowed={data.allowed_actions ?? []} />
      <ResultBlock data={data} />
      <CitizenCard citizen={data.citizen} />
      <ApplicationFormData fields={data.form_fields ?? []} data={data.form_data ?? {}} />
      <ApplicationDocuments
        manager={adminTokens}
        urlFor={(docId) => adminDocumentUrl(id, docId)}
        documents={data.documents ?? []}
        fields={data.form_fields ?? []}
      />
      <ApplicationStaffTimeline events={data.timeline ?? []} />
      <ApplicationChatPanel applicationId={id} />
    </div>
  );
}
