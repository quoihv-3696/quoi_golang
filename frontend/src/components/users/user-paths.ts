import { ADMIN_HOME } from "@/lib/admin-paths";

export const USERS_HOME = `${ADMIN_HOME}/users`;
export const STAFF_HOME = `${USERS_HOME}/staff`;
export const CITIZENS_HOME = `${USERS_HOME}/citizens`;

export const staffPath = (id: number) => `${STAFF_HOME}/${id}`;
export const citizenPath = (id: number) => `${CITIZENS_HOME}/${id}`;
export const NEW_STAFF_PATH = `${STAFF_HOME}/new`;
export const NEW_CITIZEN_PATH = `${CITIZENS_HOME}/new`;
