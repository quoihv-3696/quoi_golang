-- Chat nội bộ giữa cán bộ: thread 1-1 (direct) và thread theo hồ sơ (application, mỗi hồ sơ một thread). Tin nhắn lưu vĩnh
-- viễn, không sửa / xóa / đính kèm. Quyền xem thread hồ sơ = phạm vi xem hồ sơ (kiểm ở service, không lưu ở đây);
-- chat_participants chỉ giữ trạng thái đọc và danh sách nhận push.
CREATE TABLE chat_threads (
    id              bigserial PRIMARY KEY,
    kind            text NOT NULL CONSTRAINT chk_chat_threads_kind CHECK (kind IN ('direct', 'application')),
    application_id  bigint,
    -- "<id nhỏ>:<id lớn>" của hai cán bộ: unique để hai bên mở cùng lúc chỉ ra một thread.
    direct_key      text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    -- NULL = chưa có tin nào (thread vừa mở): chưa hiện trong danh sách.
    last_message_at timestamptz,
    CONSTRAINT chk_chat_threads_shape CHECK (
        (kind = 'direct' AND direct_key IS NOT NULL AND application_id IS NULL) OR
        (kind = 'application' AND application_id IS NOT NULL AND direct_key IS NULL)),
    CONSTRAINT fk_chat_threads_application_id FOREIGN KEY (application_id) REFERENCES applications (id) ON DELETE RESTRICT
);
CREATE UNIQUE INDEX uq_chat_threads_application ON chat_threads (application_id) WHERE application_id IS NOT NULL;
CREATE UNIQUE INDEX uq_chat_threads_direct ON chat_threads (direct_key) WHERE direct_key IS NOT NULL;

CREATE TABLE chat_participants (
    thread_id            bigint NOT NULL,
    staff_account_id     bigint NOT NULL,
    -- Tin có id <= giá trị này (của người khác) coi như đã đọc; chỉ tăng.
    last_read_message_id bigint NOT NULL DEFAULT 0,
    joined_at            timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (thread_id, staff_account_id),
    CONSTRAINT fk_chat_participants_thread_id FOREIGN KEY (thread_id) REFERENCES chat_threads (id) ON DELETE CASCADE,
    CONSTRAINT fk_chat_participants_staff_account_id FOREIGN KEY (staff_account_id) REFERENCES staff_accounts (id) ON DELETE RESTRICT
);
CREATE INDEX ix_chat_participants_staff ON chat_participants (staff_account_id);

CREATE TABLE chat_messages (
    id         bigserial PRIMARY KEY,
    thread_id  bigint NOT NULL,
    sender_id  bigint NOT NULL,
    -- Giới hạn cả ký tự lẫn byte (chữ nhiều byte / emoji không né được giới hạn dung lượng); service kiểm trước, đây là chốt cuối.
    body       text NOT NULL CONSTRAINT chk_chat_messages_body
               CHECK (char_length(body) BETWEEN 1 AND 2000 AND octet_length(body) <= 8000),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT fk_chat_messages_thread_id FOREIGN KEY (thread_id) REFERENCES chat_threads (id) ON DELETE CASCADE,
    CONSTRAINT fk_chat_messages_sender_id FOREIGN KEY (sender_id) REFERENCES staff_accounts (id) ON DELETE RESTRICT
);
-- Keyset theo thread (before_id) và đếm tin chưa đọc (id > last_read_message_id).
CREATE INDEX ix_chat_messages_thread ON chat_messages (thread_id, id);
