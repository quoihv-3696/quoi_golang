"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect } from "react";

import { servicePath, SERVICE_TYPES_HOME } from "@/components/service-types/service-type-paths";
import { buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { fetchServiceType, SERVICE_TYPES_QUERY_KEY } from "@/lib/service-types";

// Link cũ /service-types/[id]: tải dịch vụ rồi chuyển sang URL dưới nhóm của nó.
export default function LegacyServiceTypePage() {
  const { id } = useParams<{ id: string }>();
  const serviceId = Number(id);
  const router = useRouter();
  const service = useQuery({
    queryKey: [...SERVICE_TYPES_QUERY_KEY, serviceId],
    queryFn: () => fetchServiceType(serviceId),
    enabled: Number.isInteger(serviceId) && serviceId > 0,
    retry: false,
  });
  const categoryId = service.data?.category?.id;
  useEffect(() => {
    if (categoryId) router.replace(servicePath(categoryId, serviceId));
  }, [categoryId, serviceId, router]);

  if (service.isLoading || categoryId) return <Skeleton className="h-40 w-full" />;
  return (
    <div className="flex flex-col gap-3">
      <Link
        href={SERVICE_TYPES_HOME}
        className={buttonVariants({ variant: "ghost", size: "sm", className: "self-start" })}
      >
        Dịch vụ
      </Link>
      <p className="text-muted-foreground">{service.error?.message ?? "Không tìm thấy dịch vụ."}</p>
    </div>
  );
}
