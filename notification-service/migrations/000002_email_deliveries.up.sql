-- Lịch sử gửi email của notification-service: một dòng cho mỗi email đã gửi (sent) hoặc bị park vào DLQ sau khi hết lượt
-- thử (dead). event_id là id của event notification.created; email gửi lỗi giữa chừng không có dòng nào (retry đang chạy).
-- to_email là địa chỉ người nhận (dữ liệu cá nhân), không lưu thân email.
CREATE TABLE email_deliveries (
  id         bigserial PRIMARY KEY,
  event_id   uuid NOT NULL,
  event_type text NOT NULL,
  template   text NOT NULL,
  to_email   text NOT NULL,
  subject    text NOT NULL,
  message_id text NOT NULL,
  status     text NOT NULL CONSTRAINT chk_email_deliveries_status CHECK (status IN ('sent', 'dead')),
  attempts   int  NOT NULL,
  last_error text,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX ix_email_deliveries_event ON email_deliveries (event_id);
