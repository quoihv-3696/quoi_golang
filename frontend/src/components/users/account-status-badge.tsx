import { Badge } from "@/components/ui/badge";
import { ACCOUNT_STATUS_LABELS, type AccountStatus } from "@/lib/account-status";

export function AccountStatusBadge({ status }: { status: string | undefined }) {
  const locked = status === "locked";
  const label = ACCOUNT_STATUS_LABELS[(locked ? "locked" : "active") as AccountStatus];
  return locked ? <Badge variant="destructive">{label}</Badge> : <Badge variant="outline">{label}</Badge>;
}
