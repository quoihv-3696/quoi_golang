import { BrandMark } from "@/components/brand-mark";

// Khung chung cho trang đăng nhập và đổi mật khẩu của cán bộ: thanh đỏ trên cùng, logo, card giữa màn hình.
export default function AdminAuthLayout({ children }: LayoutProps<"/admin">) {
  return (
    <main className="bg-background border-primary flex min-h-svh flex-col items-center justify-center gap-6 border-t-4 p-4">
      <div className="flex flex-col items-center gap-1 text-center">
        <BrandMark />
        <h1 className="text-muted-foreground text-sm font-normal">Trang quản trị</h1>
      </div>
      {children}
    </main>
  );
}
