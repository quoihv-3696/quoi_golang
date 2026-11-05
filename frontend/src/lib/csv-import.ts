import { api, ApiError, apiErrorCode, apiErrorFields, apiErrorMessage } from "@/lib/api-client";
import { SERVICE_OPTIONS_QUERY_KEY } from "@/lib/admin-applications";
import type { components, paths } from "@/lib/api-types";
import { CITIZEN_ADMIN_QUERY_KEY } from "@/lib/citizen-admin";
import { DEPARTMENTS_QUERY_KEY } from "@/lib/departments";
import { SERVICE_TYPES_QUERY_KEY } from "@/lib/service-types";
import { STAFF_ADMIN_QUERY_KEY } from "@/lib/staff-admin";

// Import CSV (phase 18, chỉ super admin): chọn loại, kiểm tệp ở client, gửi multipart, đọc lỗi từng dòng.

export type ImportEntity = paths["/admin/import/{entity}"]["post"]["parameters"]["path"]["entity"];
export type ImportRowError = components["schemas"]["apperr.RowError"];

export const IMPORT_MAX_MB = 5;
export const IMPORT_MAX_BYTES = IMPORT_MAX_MB * 1024 * 1024;

type EntityInfo = { entity: ImportEntity; label: string; hint: string; queryKeys: readonly (readonly string[])[] };

// Thứ tự hiển thị cũng là thứ tự nên import: phòng ban trước cán bộ.
export const IMPORT_ENTITIES: readonly EntityInfo[] = [
  {
    entity: "departments",
    label: "Phòng ban",
    hint: "Import phòng ban trước khi import cán bộ.",
    queryKeys: [DEPARTMENTS_QUERY_KEY],
  },
  {
    entity: "staff",
    label: "Cán bộ",
    hint: "Phòng ban của cán bộ phải có sẵn. Tài khoản mới dùng mật khẩu mặc định và phải đổi ở lần đăng nhập đầu.",
    queryKeys: [STAFF_ADMIN_QUERY_KEY, DEPARTMENTS_QUERY_KEY],
  },
  {
    entity: "citizens",
    label: "Công dân",
    hint: "Tài khoản mới dùng mật khẩu mặc định và phải đổi ở lần đăng nhập đầu.",
    queryKeys: [CITIZEN_ADMIN_QUERY_KEY],
  },
  {
    entity: "service-types",
    label: "Dịch vụ",
    hint: "Lĩnh vực dịch vụ phải có sẵn. Dịch vụ import vào ở trạng thái tắt.",
    queryKeys: [SERVICE_TYPES_QUERY_KEY, SERVICE_OPTIONS_QUERY_KEY],
  },
];

export const importEntityInfo = (entity: ImportEntity): EntityInfo =>
  IMPORT_ENTITIES.find((e) => e.entity === entity) ?? IMPORT_ENTITIES[0];

// Kiểm tệp phía client; null = hợp lệ. Backend vẫn kiểm lại nội dung.
export function validateImportFile(file: File): string | null {
  if (!/\.csv$/i.test(file.name)) return `Tệp "${file.name}" không phải .csv.`;
  if (file.size === 0) return `Tệp "${file.name}" đang trống.`;
  if (file.size > IMPORT_MAX_BYTES) return `Tệp "${file.name}" vượt quá ${IMPORT_MAX_MB}MB.`;
  return null;
}

// ImportError là ApiError kèm các dòng lỗi (422 import_invalid).
export class ImportError extends ApiError {
  constructor(
    message: string,
    fields: Record<string, string>,
    status: number | undefined,
    code: string | undefined,
    readonly rows: ImportRowError[],
  ) {
    super(message, fields, status, code);
  }
}

// importCsv gửi tệp và trả số bản ghi đã tạo. Có lỗi thì không ghi gì (tất cả hoặc không).
export async function importCsv(entity: ImportEntity, file: File): Promise<number> {
  const body = new FormData();
  body.append("file", file);
  let result;
  try {
    result = await api.POST("/admin/import/{entity}", {
      params: { path: { entity } },
      body: { file: "" },
      // bodySerializer trả nguyên FormData: trình duyệt tự đặt Content-Type kèm boundary.
      bodySerializer: () => body,
    });
  } catch {
    // Ngoài lỗi mạng, trình duyệt cũng chặn gửi khi tệp đã bị sửa trên đĩa sau lúc chọn (Chrome: ERR_UPLOAD_FILE_CHANGED).
    throw new ApiError(
      "Chưa gửi được tệp. Nếu vừa sửa tệp, hãy chọn lại tệp; nếu không, kiểm tra kết nối rồi thử lại.",
    );
  }
  const { data, error, response } = result;
  if (!response.ok) {
    const rows = (error as { error?: { rows?: ImportRowError[] } } | undefined)?.error?.rows ?? [];
    const fallback =
      response.status === 413 ? `Tệp vượt quá ${IMPORT_MAX_MB}MB.` : "Chưa import được, vui lòng thử lại.";
    throw new ImportError(
      apiErrorMessage(error, fallback),
      apiErrorFields(error),
      response.status,
      apiErrorCode(error),
      rows,
    );
  }
  return data?.imported ?? 0;
}
