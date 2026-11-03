import { api, apiRequest, type ListMeta } from "@/lib/api-client";
import type { StaffRole } from "@/lib/admin-roles";
import type { components, paths } from "@/lib/api-types";
import { parseStatusFilter } from "@/lib/citizen-applications";

// Hồ sơ phía cán bộ (phase 15): danh sách theo tab, chi tiết đầy đủ, đánh dấu đã xem, xóa hồ sơ đã trả kết quả.

export type AdminApplicationRow = components["schemas"]["dto.AdminApplicationListItem"];
export type AdminApplicationDetail = components["schemas"]["dto.AdminApplicationDetailResponse"];
export type AdminApplicationEvent = components["schemas"]["dto.AdminApplicationEvent"];
export type AdminApplicationList = { rows: AdminApplicationRow[]; meta: ListMeta };
type ListQuery = NonNullable<paths["/admin/applications"]["get"]["parameters"]["query"]>;

// holding: tôi đang giữ; handled: tôi từng xử lý, nay không còn giữ (chỉ xem); all: toàn phạm vi (manager / super admin).
export type ApplicationTab = "holding" | "handled" | "all";

export const TAB_LABELS: Record<ApplicationTab, string> = {
  holding: "Đang xử lý",
  handled: "Đã xử lý",
  all: "Tất cả",
};

// Staff không có tab "all" (API trả 422); super admin mặc định "all", còn lại "holding".
export function tabsFor(role: StaffRole): ApplicationTab[] {
  return role === "staff" ? ["holding", "handled"] : ["holding", "handled", "all"];
}

export function defaultTab(role: StaffRole): ApplicationTab {
  return role === "super_admin" ? "all" : "holding";
}

// Tab trên URL; giá trị lạ hoặc ngoài quyền (vd. staff mở ?tab=all) thì dùng tab mặc định.
export function resolveTab(raw: string, role: StaffRole): ApplicationTab {
  return tabsFor(role).find((tab) => tab === raw) ?? defaultTab(role);
}

// Mọi query của hồ sơ phía cán bộ nằm dưới khóa này (đăng xuất xóa cả cache nên không cần dọn riêng).
export const ADMIN_APPLICATIONS_QUERY_KEY = ["admin", "applications"] as const;
export const adminApplicationListKey = (params: Record<string, string>, tab: ApplicationTab) =>
  [...ADMIN_APPLICATIONS_QUERY_KEY, "list", tab, params] as const;
export const adminApplicationDetailKey = (id: number) => [...ADMIN_APPLICATIONS_QUERY_KEY, "detail", id] as const;
export const UNSEEN_COUNT_QUERY_KEY = [...ADMIN_APPLICATIONS_QUERY_KEY, "unseen-count"] as const;

const DATE_ONLY = /^\d{4}-\d{2}-\d{2}$/;
const toNumber = (raw: string | undefined) => (raw && Number.isInteger(Number(raw)) ? Number(raw) : undefined);
const toDate = (raw: string | undefined) => (raw && DATE_ONLY.test(raw) ? raw : undefined);

// Gửi bộ lọc trên URL sang API; giá trị lạ (status, ngày sai định dạng) bị bỏ để không dính 422 vì link cũ.
export async function fetchAdminApplications(
  params: Record<string, string>,
  tab: ApplicationTab,
): Promise<AdminApplicationList> {
  const query: ListQuery = {
    tab,
    page: Number(params.page),
    size: Number(params.size),
    status: parseStatusFilter(params.status ?? ""),
    service_type_id: toNumber(params.service_type_id),
    citizen_q: params.citizen_q || undefined,
    assignee_id: toNumber(params.assignee_id),
    from: toDate(params.from),
    to: toDate(params.to),
  };
  const data = await apiRequest(
    () => api.GET("/admin/applications", { params: { query } }),
    "Không tải được danh sách hồ sơ.",
  );
  return {
    rows: data.data ?? [],
    meta: {
      page: data.meta?.page ?? query.page ?? 1,
      size: data.meta?.size ?? query.size ?? 20,
      total: data.meta?.total ?? 0,
    },
  };
}

export function fetchAdminApplication(id: number): Promise<AdminApplicationDetail> {
  return apiRequest(() => api.GET("/admin/applications/{id}", { params: { path: { id } } }), "Không tải được hồ sơ.");
}

export async function fetchUnseenCount(): Promise<number> {
  const data = await apiRequest(() => api.GET("/admin/applications/unseen-count"), "Không tải được số hồ sơ mới.");
  return data.count ?? 0;
}

export async function markApplicationSeen(id: number): Promise<void> {
  await apiRequest(
    () => api.POST("/admin/applications/{id}/seen", { params: { path: { id } } }),
    "Chưa đánh dấu được hồ sơ đã xem.",
  );
}

// Chỉ super admin, và chỉ khi hồ sơ đã trả kết quả (409 nếu chưa).
export async function deleteAdminApplication(id: number): Promise<void> {
  await apiRequest(
    () => api.DELETE("/admin/applications/{id}", { params: { path: { id } } }),
    "Chưa xóa được hồ sơ, vui lòng thử lại.",
  );
}

// Liên kết tải tệp (cookie cùng origin đi kèm); server trả attachment nên trình duyệt tự tải xuống.
export const adminDocumentUrl = (id: number, docId: number) => `/api/admin/applications/${id}/documents/${docId}`;
