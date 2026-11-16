import { CITIZEN_APPLICATIONS, CITIZEN_NOTIFICATIONS, CITIZEN_PROFILE } from "@/lib/citizen-paths";

export type CitizenNavLink = {
  href: string;
  label: string;
  // Hiện ở thanh menu ngang (>= sm); menu mobile hiện toàn bộ.
  inHeader: boolean;
};

// Mục menu đang ở: "Danh mục dịch vụ" gồm trang chủ và trang dịch vụ, các mục khác khớp theo tiền tố.
export function isActive(pathname: string, href: string) {
  if (href === "/") return pathname === "/" || pathname === "/services" || pathname.startsWith("/services/");
  return pathname === href || pathname.startsWith(`${href}/`);
}

// Danh sách link menu công dân. Tài khoản phải đổi mật khẩu bị API chặn hồ sơ / thông báo (403) nên chỉ còn các
// link không cần quyền đó; khách chỉ thấy link công khai.
export function citizenNavLinks({
  signedIn,
  mustChangePassword,
}: {
  signedIn: boolean;
  mustChangePassword: boolean;
}): CitizenNavLink[] {
  const links: CitizenNavLink[] = [{ href: "/", label: "Danh mục dịch vụ", inHeader: true }];
  if (signedIn && !mustChangePassword) {
    links.push(
      { href: CITIZEN_APPLICATIONS, label: "Hồ sơ của tôi", inHeader: true },
      { href: CITIZEN_NOTIFICATIONS, label: "Thông báo", inHeader: false },
    );
  }
  if (signedIn) links.push({ href: CITIZEN_PROFILE, label: "Hồ sơ cá nhân", inHeader: false });
  return links;
}
