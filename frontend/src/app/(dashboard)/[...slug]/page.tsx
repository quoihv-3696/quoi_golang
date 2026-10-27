import { notFound } from "next/navigation";

// Mọi URL chưa có trang vẫn nằm trong khung quản trị: DashboardShell chặn module ngoài quyền,
// còn lại hiển thị (dashboard)/not-found.tsx thay cho trang 404 trơn.
export default function UnknownDashboardPage() {
  notFound();
}
