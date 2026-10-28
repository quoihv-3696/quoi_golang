"use client";

import { useQuery } from "@tanstack/react-query";
import { ArrowLeft } from "lucide-react";
import Link from "next/link";
import { useParams } from "next/navigation";

import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { fetchService, formatFee, requirementItems, SERVICE_CATALOG_QUERY_KEY } from "@/lib/service-catalog";

// Chi tiết một dịch vụ: mô tả, giấy tờ cần nộp, thời hạn, lệ phí, cơ quan tiếp nhận và thông tin cần khai.
export function ServiceDetailView() {
  const { id } = useParams<{ id: string }>();
  const serviceId = Number(id);
  const service = useQuery({
    queryKey: [...SERVICE_CATALOG_QUERY_KEY, "service", serviceId],
    queryFn: () => fetchService(serviceId),
    enabled: Number.isInteger(serviceId) && serviceId > 0,
  });

  const back = (
    <Link href="/" className={buttonVariants({ variant: "ghost", size: "sm", className: "self-start" })}>
      <ArrowLeft />
      Danh mục dịch vụ
    </Link>
  );

  if (service.isLoading) return <Skeleton className="h-80 w-full rounded-xl" />;
  if (service.error) return <p className="text-destructive text-sm">Không tải được dịch vụ, vui lòng thử lại.</p>;
  const data = service.data;
  if (!data) {
    return (
      <div className="flex flex-col gap-3">
        {back}
        <p className="text-muted-foreground">Không tìm thấy dịch vụ.</p>
      </div>
    );
  }

  const requirements = requirementItems(data.requirements);
  const facts = [
    ["Mã thủ tục", data.code],
    ["Thời hạn giải quyết", `${data.processing_time_days} ngày làm việc`],
    ["Lệ phí", formatFee(data.fee)],
    ["Cơ quan tiếp nhận", [data.department.name, data.department.address].filter(Boolean).join(" — ")],
  ];

  return (
    <div className="flex flex-col gap-4">
      {back}
      <div className="flex flex-col gap-2">
        <Badge variant="secondary" className="self-start">
          {data.category.name}
        </Badge>
        <h1 className="text-2xl font-semibold">{data.name}</h1>
        {data.description && <p className="text-muted-foreground">{data.description}</p>}
      </div>

      <div className="grid gap-4 lg:grid-cols-3">
        {requirements.length > 0 && (
          <Card className="lg:col-span-2">
            <CardHeader>
              <CardTitle>Giấy tờ cần chuẩn bị</CardTitle>
            </CardHeader>
            <CardContent>
              <ul className="list-disc space-y-1 pl-5">
                {requirements.map((item) => (
                  <li key={item}>{item}</li>
                ))}
              </ul>
            </CardContent>
          </Card>
        )}
        <Card>
          <CardHeader>
            <CardTitle>Thông tin thủ tục</CardTitle>
          </CardHeader>
          <CardContent>
            <dl className="grid gap-3 text-sm">
              {facts.map(([label, value]) => (
                <div key={label}>
                  <dt className="text-muted-foreground">{label}</dt>
                  <dd>{value}</dd>
                </div>
              ))}
            </dl>
          </CardContent>
        </Card>
      </div>

      {data.form_fields.length > 0 && (
        <Card>
          <CardHeader>
            <CardTitle>Thông tin cần khai khi nộp hồ sơ</CardTitle>
          </CardHeader>
          <CardContent>
            <ul className="grid gap-1 text-sm sm:grid-cols-2">
              {data.form_fields.map((field) => (
                <li key={field.key}>
                  {field.label}
                  {field.required && <span className="text-destructive"> *</span>}
                  {field.options && <span className="text-muted-foreground"> ({field.options.join(" / ")})</span>}
                </li>
              ))}
            </ul>
          </CardContent>
        </Card>
      )}

      <div className="flex flex-wrap items-center gap-3">
        <Button disabled>Nộp hồ sơ trực tuyến</Button>
        <span className="text-muted-foreground text-sm">Chức năng nộp hồ sơ trực tuyến sắp có.</span>
      </div>
    </div>
  );
}
