import type { ServiceDetail } from "@/lib/service-catalog";
import { SAMPLE_CATEGORIES, toSampleServices } from "@/lib/service-catalog-sample/base";
import { JUSTICE_TRANSPORT_POWER_ROWS } from "@/lib/service-catalog-sample/justice-transport-power-rows";
import { RESIDENCE_AND_IDENTITY_ROWS } from "@/lib/service-catalog-sample/residence-and-identity-rows";

// Danh mục dịch vụ mẫu — TẠM (phase 06b), xem base.ts.
export { SAMPLE_CATEGORIES };

export const SAMPLE_SERVICES: readonly ServiceDetail[] = toSampleServices([
  ...RESIDENCE_AND_IDENTITY_ROWS,
  ...JUSTICE_TRANSPORT_POWER_ROWS,
]);
