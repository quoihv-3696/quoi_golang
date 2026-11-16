import { Building2, Clock, Wallet } from "lucide-react";
import Link from "next/link";

import { Card, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { publicServicePath } from "@/lib/citizen-paths";
import { formatFee, type ServiceSummary } from "@/lib/service-catalog";

// Thẻ một dịch vụ trên trang chủ; bấm vào mở trang chi tiết.
export function ServiceCard({ service }: { service: ServiceSummary }) {
  return (
    <Link
      href={publicServicePath(service.id)}
      className="group focus-visible:ring-ring rounded-xl focus-visible:ring-2"
    >
      <Card className="hover:border-primary-border h-full transition-colors">
        <CardHeader className="gap-2">
          <CardTitle className="group-hover:text-primary leading-snug transition-colors">{service.name}</CardTitle>
          <CardDescription className="flex flex-col gap-1">
            <span className="flex items-center gap-1.5">
              <Clock className="size-3.5" />
              {service.processing_time_days} ngày làm việc
            </span>
            <span className="flex items-center gap-1.5">
              <Wallet className="size-3.5" />
              {formatFee(service.fee)}
            </span>
            <span className="flex items-center gap-1.5">
              <Building2 className="size-3.5" />
              {service.department.name}
            </span>
          </CardDescription>
        </CardHeader>
      </Card>
    </Link>
  );
}
