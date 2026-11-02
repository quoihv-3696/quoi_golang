"use client";

import { useQuery } from "@tanstack/react-query";
import { ArrowLeft } from "lucide-react";
import Link from "next/link";
import { useParams } from "next/navigation";

import { Badge } from "@/components/ui/badge";
import { buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { useCurrentCitizen } from "@/hooks/use-current-citizen";
import { serviceApplyPath } from "@/lib/citizen-paths";
import {
  fetchService,
  fieldTypeLabel,
  formatFee,
  SERVICE_CATALOG_QUERY_KEY,
  type ServiceFormField,
} from "@/lib/service-catalog";

function documentNote(field: ServiceFormField): string {
  return [field.required ? "bắt buộc" : "không bắt buộc", field.multiple && "có thể nộp nhiều tệp"]
    .filter(Boolean)
    .join(", ");
}

// Chi tiết một dịch vụ: mô tả, giấy tờ cần nộp, thời hạn, lệ phí, cơ quan tiếp nhận và thông tin cần khai.
export function ServiceDetailView() {
  const { id } = useParams<{ id: string }>();
  const serviceId = Number(id);
  const { signedIn } = useCurrentCitizen();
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

  // Trường kiểu file là giấy tờ cần nộp; các trường còn lại là thông tin khai trên biểu mẫu.
  const documents = data.form_fields.filter((f) => f.type === "file");
  const declared = data.form_fields.filter((f) => f.type !== "file");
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
        {(documents.length > 0 || data.requirements) && (
          <Card className="lg:col-span-2">
            <CardHeader>
              <CardTitle>Giấy tờ cần nộp</CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-3">
              {documents.length > 0 && (
                <ul className="list-disc space-y-1 pl-5">
                  {documents.map((field) => (
                    <li key={field.key}>
                      {field.label} <span className="text-muted-foreground text-sm">({documentNote(field)})</span>
                      {field.help && <p className="text-muted-foreground text-sm">{field.help}</p>}
                    </li>
                  ))}
                </ul>
              )}
              {data.requirements && (
                <p className="bg-muted rounded-md p-3 text-sm whitespace-pre-line">
                  <span className="font-medium">Lưu ý: </span>
                  {data.requirements}
                </p>
              )}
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

      {declared.length > 0 && (
        <Card>
          <CardHeader>
            <CardTitle>Thông tin cần khai khi nộp hồ sơ</CardTitle>
          </CardHeader>
          <CardContent>
            <ul className="grid gap-2 text-sm sm:grid-cols-2">
              {declared.map((field) => (
                <li key={field.key}>
                  {field.label}
                  {field.required && <span className="text-destructive"> *</span>}
                  <span className="text-muted-foreground"> — {fieldTypeLabel(field.type)}</span>
                  {field.options && <span className="text-muted-foreground"> ({field.options.join(" / ")})</span>}
                  {field.help && <p className="text-muted-foreground">{field.help}</p>}
                </li>
              ))}
            </ul>
          </CardContent>
        </Card>
      )}

      <div className="flex flex-wrap items-center gap-3">
        <Link href={serviceApplyPath(data.id)} className={buttonVariants()}>
          Nộp hồ sơ trực tuyến
        </Link>
        {!signedIn && (
          <span className="text-muted-foreground text-sm">Bạn cần đăng nhập tài khoản công dân để nộp hồ sơ.</span>
        )}
      </div>
    </div>
  );
}
