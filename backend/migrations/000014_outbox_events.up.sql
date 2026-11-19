-- Transactional outbox: event ghi CÙNG transaction với thay đổi dữ liệu (rollback thì không có event); relay
-- (internal/outbox) đẩy sang exchange psms.events rồi đặt published_at. Giao at-least-once: crash giữa publish và COMMIT
-- thì event được gửi lại, consumer chống trùng theo id.
CREATE TABLE outbox_events (
    -- Event id: Envelope.id và MessageId của message, khóa chống trùng của consumer.
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Đối tượng gốc của event ('notification', 'account', ...): để tra cứu khi điều tra, relay không đọc.
    aggregate       text NOT NULL,
    aggregate_id    text NOT NULL,
    -- Routing key trên psms.events (vd. notification.created). Tập mở theo phase nên không CHECK.
    type            text NOT NULL,
    -- Phiên bản schema của payload.
    version         int NOT NULL DEFAULT 1,
    payload         jsonb NOT NULL,
    -- X-Request-ID của request tạo event (theo dấu xuyên service); NULL khi event sinh ngoài request.
    request_id      text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    -- Relay chỉ lấy row tới hạn; publish lỗi thì lùi min(2^attempts giây, 5 phút) để row lỗi không chiếm đầu lô mãi.
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    published_at    timestamptz,
    attempts        int NOT NULL DEFAULT 0,
    last_error      text
);
-- Relay: row chưa publish tới hạn theo thứ tự hạn rồi thứ tự tạo (FOR UPDATE SKIP LOCKED theo lô).
CREATE INDEX ix_outbox_events_due ON outbox_events (next_attempt_at, created_at) WHERE published_at IS NULL;
-- Độ trễ outbox (/api/health, WARN của relay): min(created_at) của row chưa publish đọc thẳng đầu index thay vì quét cả
-- hàng đợi — hàng đợi phình đúng lúc RabbitMQ tắt.
CREATE INDEX ix_outbox_events_unpublished_created ON outbox_events (created_at) WHERE published_at IS NULL;
-- Janitor: xóa row đã publish quá 7 ngày.
CREATE INDEX ix_outbox_events_published ON outbox_events (published_at) WHERE published_at IS NOT NULL;
