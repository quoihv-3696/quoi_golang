import createClient from "openapi-fetch";

import type { paths } from "@/lib/api-types";

// Client gõ kiểu theo Swagger của backend (`make gen-api` sinh api-types.ts).
// Gọi qua /api của chính Next (rewrite sang Go) nên cookie đăng nhập đi kèm mọi request.
export const api = createClient<paths>({ baseUrl: "/api", credentials: "include" });

// Phần meta của mọi API danh sách (phase 02): {"data":[...],"meta":{page,size,total}}.
export type ListMeta = { page: number; size: number; total: number };
