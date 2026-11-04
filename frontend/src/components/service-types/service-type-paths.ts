import { ADMIN_SERVICE_TYPES } from "@/lib/admin-paths";

export const categoryPath = (categoryId: number) => `${ADMIN_SERVICE_TYPES}/categories/${categoryId}`;

// Dịch vụ nằm dưới nhóm của nó nên URL cho biết nhóm.
export const servicePath = (categoryId: number, serviceId: number) =>
  `${categoryPath(categoryId)}/services/${serviceId}`;

export const newServicePath = (categoryId: number) => `${categoryPath(categoryId)}/services/new`;
