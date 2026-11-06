"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft } from "lucide-react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

import { ApplyForm } from "@/components/citizen/apply-form";
import { ApplySuccess } from "@/components/citizen/apply-success";
import { LoadError } from "@/components/citizen/load-error";
import { buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useRequireCitizen } from "@/hooks/use-require-citizen";
import type { ApplyValues } from "@/lib/application-schema";
import type { SubmittedApplication } from "@/lib/application-submit";
import { CITIZEN_PASSWORD, publicServicePath, serviceApplyPath } from "@/lib/citizen-paths";
import { CITIZEN_PROFILE_QUERY_PREFIX } from "@/lib/citizen-profile";
import { fetchService, SERVICE_CATALOG_QUERY_KEY } from "@/lib/service-catalog";

// Trang nộp hồ sơ: khách về đăng nhập (quay lại đúng trang này sau đó), phiên hết hạn giữa chừng thì đăng nhập lại tại chỗ; tài khoản phải đổi mật khẩu (cờ
// must_change_password của /api/me) được chuyển sang trang đổi mật khẩu trước khi dựng form.
export function ApplyView() {
  const { id } = useParams<{ id: string }>();
  const { citizen, guest, error, refetch } = useRequireCitizen(serviceApplyPath(id), {
    requirePasswordChanged: true,
    // Phiên hết hạn giữa lúc đang nhập: giữ form, hộp thoại đăng nhập lại ở layout.
    keepOnSessionExpired: true,
  });

  if (citizen) return <ApplyContent serviceId={Number(id)} />;
  if (error && !guest) return <LoadError message={error.message} onRetry={() => void refetch()} />;
  return <Skeleton className="h-64 w-full" />;
}

function ApplyContent({ serviceId }: { serviceId: number }) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const valid = Number.isInteger(serviceId) && serviceId > 0;
  const service = useQuery({
    // Dùng chung bộ nhớ đệm với trang chi tiết dịch vụ.
    queryKey: [...SERVICE_CATALOG_QUERY_KEY, "service", serviceId],
    queryFn: () => fetchService(serviceId),
    enabled: valid,
    refetchOnWindowFocus: false,
  });
  const [submitted, setSubmitted] = useState<SubmittedApplication | null>(null);
  // Tăng khi cần dựng lại form từ biểu mẫu mới; carried là nội dung đang nhập để giữ lại phần còn dùng được.
  const [formVersion, setFormVersion] = useState(0);
  const [carried, setCarried] = useState<ApplyValues | undefined>();

  async function handleReload(values: ApplyValues, message: string, reason: "stale" | "gone") {
    const fresh = await service.refetch();
    if (reason === "gone" || fresh.data === null) {
      // Dịch vụ không còn nhận hồ sơ: hiện thông báo không tìm thấy thay cho form.
      toast.error(message);
      return;
    }
    if (fresh.isSuccess) {
      setCarried(values);
      setFormVersion((v) => v + 1);
      toast.error(message, {
        description: "Đã tải lại biểu mẫu mới nhất; nội dung bạn đã nhập được giữ lại nếu còn phù hợp.",
      });
      return;
    }
    // Tải lại hỏng: giữ form đang nhập, người dùng nộp lại sau.
    toast.error(message, { description: "Chưa tải lại được biểu mẫu mới nhất; vui lòng thử nộp lại sau." });
  }

  function handleSubmitted(application: SubmittedApplication) {
    setSubmitted(application);
    // Danh sách hồ sơ gần đây ở trang cá nhân đã cũ.
    void queryClient.invalidateQueries({ queryKey: CITIZEN_PROFILE_QUERY_PREFIX });
    window.scrollTo({ top: 0 });
  }

  const back = (
    <Link href="/" className={buttonVariants({ variant: "ghost", size: "sm", className: "self-start" })}>
      <ArrowLeft />
      Danh mục dịch vụ
    </Link>
  );

  if (valid && service.isLoading) return <Skeleton className="h-80 w-full rounded-xl" />;
  if (service.error) {
    return <LoadError message="Không tải được dịch vụ, vui lòng thử lại." onRetry={() => void service.refetch()} />;
  }
  const data = service.data;
  if (!data) {
    return (
      <div className="flex flex-col gap-3">
        {back}
        <p className="text-muted-foreground">Dịch vụ không tồn tại hoặc hiện không nhận hồ sơ trực tuyến.</p>
      </div>
    );
  }
  if (submitted) return <ApplySuccess application={submitted} serviceName={data.name} />;

  return (
    <div className="mx-auto flex w-full max-w-3xl flex-col gap-4">
      <Link
        href={publicServicePath(data.id)}
        className={buttonVariants({ variant: "ghost", size: "sm", className: "self-start" })}
      >
        <ArrowLeft />
        Chi tiết dịch vụ
      </Link>
      <ApplyForm
        key={formVersion}
        service={data}
        initialValues={carried}
        onSubmitted={handleSubmitted}
        onReload={handleReload}
        onPasswordRequired={() => router.replace(CITIZEN_PASSWORD)}
      />
    </div>
  );
}
