"use client";

import { ArrowLeft } from "lucide-react";
import Link from "next/link";

import { ServiceTypeForm } from "@/components/service-types/service-type-form";
import { buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useCurrentAdmin } from "@/hooks/use-current-admin";
import { ADMIN_HOME } from "@/lib/admin-paths";

const LIST = `${ADMIN_HOME}/service-types`;

// Tạo dịch vụ mới (chỉ super admin; API cũng chặn các vai trò khác).
export default function NewServiceTypePage() {
  const { data: admin, isLoading } = useCurrentAdmin();
  const back = (
    <Link href={LIST} className={buttonVariants({ variant: "ghost", size: "sm", className: "self-start" })}>
      <ArrowLeft />
      Danh sách dịch vụ
    </Link>
  );
  if (isLoading) return <Skeleton className="h-40 w-full" />;
  if (admin?.role !== "super_admin") {
    return (
      <div className="flex flex-col gap-3">
        {back}
        <p className="text-muted-foreground">Chỉ quản trị hệ thống được thêm dịch vụ.</p>
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-6">
      {back}
      <h2 className="text-xl font-semibold">Thêm dịch vụ</h2>
      <ServiceTypeForm />
    </div>
  );
}
