// Báo cho giao diện quản trị rằng API vừa trả 403 account_locked (tài khoản đang đăng nhập bị khóa), để đăng xuất và
// về trang đăng nhập. Tách khỏi api-client để api-client chỉ phát sự kiện, còn việc điều hướng do AccountLockedWatcher làm.
type Listener = () => void;

const listeners = new Set<Listener>();

export function emitAdminLocked() {
  for (const listener of listeners) listener();
}

export function subscribeAdminLocked(listener: Listener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}
