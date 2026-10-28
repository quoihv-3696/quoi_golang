import Link from "next/link";

import { Button } from "@/components/ui/button";
import { ADMIN_HOME } from "@/lib/admin-paths";

export default function DashboardNotFound() {
  return (
    <div className="flex flex-col items-start gap-3">
      <p className="text-muted-foreground">Trang không tồn tại hoặc chức năng chưa được làm.</p>
      <Button variant="outline" render={<Link href={ADMIN_HOME} />}>
        Về trang chủ
      </Button>
    </div>
  );
}
