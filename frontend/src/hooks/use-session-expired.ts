"use client";

import { useSyncExternalStore } from "react";

// Trạng thái "phiên đăng nhập hết hạn giữa chừng" dùng chung giữa useRequireCitizen (trang cần đăng nhập, biết khi nào
// 401 xảy ra) và SessionExpiredDialog (một hộp thoại duy nhất ở layout). expiredCitizenIdNumber là CCCD của công dân
// vừa hết phiên (để khóa ô CCCD), null khi phiên còn hiệu lực.
type Listener = () => void;

let expiredCitizenIdNumber: string | null = null;
const listeners = new Set<Listener>();

// markSessionExpired(cccd) mở hộp thoại, markSessionExpired(null) đóng.
export function markSessionExpired(citizenIdNumber: string | null) {
  if (expiredCitizenIdNumber === citizenIdNumber) return;
  expiredCitizenIdNumber = citizenIdNumber;
  for (const listener of listeners) listener();
}

function subscribe(listener: Listener) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

// true trong lúc phiên hết hạn chờ đăng nhập lại: các query cần đăng nhập đặt enabled: !expired để không gọi tiếp (mỗi lời
// gọi chỉ nhận thêm 401) và tự tải lại khi đăng nhập xong.
export function useIsSessionExpired(): boolean {
  return useSessionExpired() !== null;
}

export function useSessionExpired(): string | null {
  return useSyncExternalStore(
    subscribe,
    () => expiredCitizenIdNumber,
    () => null,
  );
}
