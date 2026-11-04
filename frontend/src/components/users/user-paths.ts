import { ADMIN_USERS } from "@/lib/admin-paths";

export const STAFF_HOME = `${ADMIN_USERS}/staff`;
export const CITIZENS_HOME = `${ADMIN_USERS}/citizens`;

export const staffPath = (id: number) => `${STAFF_HOME}/${id}`;
export const citizenPath = (id: number) => `${CITIZENS_HOME}/${id}`;
export const NEW_STAFF_PATH = `${STAFF_HOME}/new`;
export const NEW_CITIZEN_PATH = `${CITIZENS_HOME}/new`;
