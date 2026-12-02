// Sự kiện realtime server gửi xuống + tín hiệu cục bộ. Thêm loại sự kiện mới (chat #51...) = thêm một dòng vào map này;
// client và bus không cần sửa, hook use-realtime-event tự có kiểu dữ liệu đúng.
export type RealtimeEventMap = {
  "notification.created": { notification_id: number; application_id: number };
  // Tin chat mới (#51): chỉ mang id, client tải nội dung qua REST (REST kiểm quyền).
  "chat.message.created": { thread_id: number; message_id: number };
  // Digest hồ sơ tồn đọng buổi sáng (#53) tới manager: chỉ tổng số + ngưỡng ngày, danh sách xem ở trang hồ sơ.
  "digest.created": { total: number; stale_days: number };
  // Server báo client có thể đã lỡ sự kiện (Redis mất kết nối...): tải lại dữ liệu.
  resync: undefined;
  // Cục bộ (không do server gửi): vừa xác thực lại thành công sau một lần mất kết nối.
  reconnected: undefined;
};
export type RealtimeEventType = keyof RealtimeEventMap;
export type RealtimeHandler<T extends RealtimeEventType> = (data: RealtimeEventMap[T]) => void;

// Bus đồng bộ, ổn định suốt vòng đời provider (client tạo lại khi đăng nhập / đăng xuất thì người nghe không phải đăng ký lại).
export function createRealtimeBus() {
  const handlers = new Map<string, Set<(data: never) => void>>();
  return {
    subscribe<T extends RealtimeEventType>(type: T, handler: RealtimeHandler<T>): () => void {
      const set = handlers.get(type) ?? new Set();
      set.add(handler);
      handlers.set(type, set);
      return () => {
        set.delete(handler);
      };
    },
    // Loại không ai nghe (hoặc server gửi loại mới) thì bỏ qua êm. Một handler lỗi không làm hỏng handler khác.
    emit(type: string, data: unknown) {
      for (const handler of handlers.get(type) ?? []) {
        try {
          (handler as (data: unknown) => void)(data);
        } catch (error) {
          console.error(`Realtime handler lỗi (${type})`, error instanceof Error ? error.message : "unknown");
        }
      }
    },
  };
}
export type RealtimeBus = ReturnType<typeof createRealtimeBus>;
