import { api, apiRequest, type ListMeta } from "@/lib/api-client";
import type { components } from "@/lib/api-types";

export type Department = components["schemas"]["dto.DepartmentResponse"];
export type DepartmentMember = components["schemas"]["dto.DepartmentMemberResponse"];
export type StaffCandidate = components["schemas"]["dto.StaffCandidateResponse"];
export type DepartmentInput = { code: string; name: string; address?: string | null; leader_id?: number | null };
// Sửa phải gửi kèm updated_at đã đọc (khóa lạc quan): phòng ban bị sửa ở nơi khác sau lúc đọc thì API trả 409.
export type DepartmentUpdate = DepartmentInput & { updated_at: string };

export const DEPARTMENTS_QUERY_KEY = ["admin", "departments"] as const;

export async function fetchDepartments(
  params: Record<string, string>,
): Promise<{ rows: Department[]; meta: ListMeta }> {
  const query = { page: Number(params.page), size: Number(params.size), q: params.q || undefined };
  const data = await apiRequest(
    () => api.GET("/admin/departments", { params: { query } }),
    "Không tải được danh sách phòng ban.",
  );
  return {
    rows: data.data ?? [],
    meta: { page: data.meta?.page ?? query.page, size: data.meta?.size ?? query.size, total: data.meta?.total ?? 0 },
  };
}

const ALL_PAGE_SIZE = 100;
const ALL_MAX_PAGES = 10;

// fetchAllDepartments đọc lần lượt từng trang (size tối đa 100 của API) tới khi đủ total, tối đa ALL_MAX_PAGES trang, cho
// các ô chọn / bộ lọc phòng ban cần thấy mọi phòng.
export async function fetchAllDepartments(): Promise<Department[]> {
  const all: Department[] = [];
  for (let page = 1; page <= ALL_MAX_PAGES; page++) {
    const { rows, meta } = await fetchDepartments({ page: String(page), size: String(ALL_PAGE_SIZE) });
    all.push(...rows);
    if (rows.length === 0 || all.length >= meta.total) break;
  }
  return all;
}

export function fetchDepartment(id: number): Promise<Department> {
  return apiRequest(
    () => api.GET("/admin/departments/{id}", { params: { path: { id } } }),
    "Không tải được phòng ban.",
  );
}

export async function fetchDepartmentMembers(id: number): Promise<DepartmentMember[]> {
  const data = await apiRequest(
    () => api.GET("/admin/departments/{id}/staff", { params: { path: { id } } }),
    "Không tải được danh sách cán bộ.",
  );
  return data.data ?? [];
}

export async function fetchStaffCandidates(id: number, q: string): Promise<StaffCandidate[]> {
  const data = await apiRequest(
    () =>
      api.GET("/admin/departments/{id}/staff-candidates", { params: { path: { id }, query: { q: q || undefined } } }),
    "Không tải được danh sách cán bộ.",
  );
  return data.data ?? [];
}

export function createDepartment(body: DepartmentInput): Promise<Department> {
  return apiRequest(() => api.POST("/admin/departments", { body }), "Chưa tạo được phòng ban.");
}

// updateDepartment thay toàn bộ thông tin (PUT): leader_id null = bỏ trưởng phòng.
export function updateDepartment(id: number, body: DepartmentUpdate): Promise<Department> {
  return apiRequest(
    () => api.PUT("/admin/departments/{id}", { params: { path: { id } }, body }),
    "Chưa lưu được phòng ban.",
  );
}

export async function deleteDepartment(id: number): Promise<void> {
  await apiRequest(
    () => api.DELETE("/admin/departments/{id}", { params: { path: { id } } }),
    "Chưa xóa được phòng ban.",
  );
}

export async function addDepartmentMember(id: number, staffAccountId: number): Promise<void> {
  await apiRequest(
    () =>
      api.POST("/admin/departments/{id}/staff", {
        params: { path: { id } },
        body: { staff_account_id: staffAccountId },
      }),
    "Chưa thêm được cán bộ.",
  );
}

export async function removeDepartmentMember(id: number, staffAccountId: number): Promise<void> {
  await apiRequest(
    () =>
      api.DELETE("/admin/departments/{id}/staff/{staffAccountId}", {
        params: { path: { id, staffAccountId } },
      }),
    "Chưa gỡ được cán bộ.",
  );
}

// departmentUpdate lấy thông tin đang hiển thị của phòng ban để PUT (vd. chỉ đổi trưởng phòng), kèm updated_at đã đọc.
export function departmentUpdate(department: Department, leaderId: number | null): DepartmentUpdate {
  return {
    code: department.code ?? "",
    name: department.name ?? "",
    address: department.address ?? null,
    leader_id: leaderId,
    updated_at: department.updated_at ?? "",
  };
}
