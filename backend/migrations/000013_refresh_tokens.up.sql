-- Refresh token xoay vòng cho phiên đăng nhập. Raw token chỉ nằm ở cookie của client; DB chỉ giữ sha256(raw).
-- family_id gom chuỗi token sinh ra từ một lần đăng nhập: trình lại token đã xoay (reuse) thì thu hồi cả family.
CREATE TABLE refresh_tokens (
    id                bigserial PRIMARY KEY,
    token_hash        bytea NOT NULL UNIQUE,
    family_id         uuid NOT NULL,
    account_type      text NOT NULL,
    -- Không FK: tài khoản nằm ở hai bảng (citizens / staff_accounts).
    account_id        bigint NOT NULL,
    -- Mốc đổi mật khẩu (µs Unix, 0 = chưa đổi) lúc cấp; lệch mốc hiện tại của tài khoản thì không được refresh.
    password_version  bigint NOT NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    -- min(now + REFRESH_TOKEN_TTL, family_expires_at)
    expires_at        timestamptz NOT NULL,
    -- Lúc đăng nhập + REFRESH_FAMILY_MAX_AGE; token con kế thừa nên chuỗi xoay không sống vô hạn.
    family_expires_at timestamptz NOT NULL,
    rotated_at        timestamptz,
    replaced_by       bigint,
    revoked_at        timestamptz,
    created_ip        text,
    user_agent        text,
    CONSTRAINT fk_refresh_tokens_replaced_by FOREIGN KEY (replaced_by) REFERENCES refresh_tokens (id) ON DELETE SET NULL,
    CONSTRAINT chk_refresh_tokens_account_type CHECK (account_type IN ('citizen', 'staff'))
);
CREATE INDEX ix_refresh_tokens_family ON refresh_tokens (family_id);
-- Không partial: DeleteExpired (đăng nhập) lọc theo expires_at, RevokeAccount lọc revoked_at; cả hai đều đi qua index này.
CREATE INDEX ix_refresh_tokens_account ON refresh_tokens (account_type, account_id);
