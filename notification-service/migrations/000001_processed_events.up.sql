-- Event đã xử lý theo từng consumer: giao at-least-once nên consumer claim (event_id, consumer) bằng
-- INSERT ... ON CONFLICT DO NOTHING trong transaction trước khi làm việc; claim không được = event trùng, bỏ qua.
CREATE TABLE processed_events (
  event_id     uuid NOT NULL,
  consumer     text NOT NULL,
  processed_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (event_id, consumer)
);

-- Dọn bản ghi cũ theo processed_at.
CREATE INDEX ix_processed_events_processed_at ON processed_events (processed_at);
