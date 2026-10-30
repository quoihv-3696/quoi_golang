import { ADMIN_HOME } from "@/lib/admin-paths";

export const SERVICE_TYPES_HOME = `${ADMIN_HOME}/service-types`;

export const categoryPath = (categoryId: number) => `${SERVICE_TYPES_HOME}/categories/${categoryId}`;

// Dịch vụ nằm dưới nhóm của nó nên URL cho biết nhóm.
export const servicePath = (categoryId: number, serviceId: number) =>
  `${categoryPath(categoryId)}/services/${serviceId}`;

export const newServicePath = (categoryId: number) => `${categoryPath(categoryId)}/services/new`;
