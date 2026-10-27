-- Schema ban đầu: 12 bảng theo docs/database-erd.md.
-- Tên ràng buộc (fk_*, chk_*, idx_*) được test và mã lỗi dựa vào, đổi tên thì sửa cả hai.

CREATE TABLE application_statuses (
    code       varchar(30)  PRIMARY KEY,
    name       varchar(100) NOT NULL,
    sort_order bigint       NOT NULL,
    is_final   boolean      NOT NULL
);

CREATE TABLE service_categories (
    id         bigserial PRIMARY KEY,
    code       varchar(50)  NOT NULL,
    name       varchar(255) NOT NULL,
    created_at timestamptz,
    updated_at timestamptz
);
CREATE UNIQUE INDEX idx_service_categories_code ON service_categories (code);

CREATE TABLE departments (
    id         bigserial PRIMARY KEY,
    code       varchar(50)  NOT NULL,
    name       varchar(255) NOT NULL,
    address    varchar(500),
    leader_id  bigint,
    created_at timestamptz,
    updated_at timestamptz
);
CREATE UNIQUE INDEX idx_departments_code ON departments (code);
CREATE UNIQUE INDEX idx_departments_leader_id ON departments (leader_id);

CREATE TABLE staff_accounts (
    id                   bigserial PRIMARY KEY,
    email                varchar(255) NOT NULL,
    password_hash        varchar(255) NOT NULL,
    must_change_password boolean      NOT NULL,
    full_name            varchar(255) NOT NULL,
    phone                varchar(20),
    address              varchar(500),
    role                 varchar(20)  NOT NULL,
    status               varchar(20)  NOT NULL DEFAULT 'active',
    department_id        bigint,
    last_login_at        timestamptz,
    created_at           timestamptz,
    updated_at           timestamptz,
    deleted_at           timestamptz,
    CONSTRAINT fk_staff_accounts_department_id FOREIGN KEY (department_id) REFERENCES departments (id) ON DELETE RESTRICT,
    CONSTRAINT chk_staff_accounts_role CHECK (role IN ('staff', 'manager', 'super_admin')),
    CONSTRAINT chk_staff_accounts_status CHECK (status IN ('active', 'locked'))
);
CREATE UNIQUE INDEX idx_staff_accounts_email_active ON staff_accounts (email) WHERE deleted_at IS NULL;
CREATE INDEX idx_staff_accounts_role ON staff_accounts (role);
CREATE INDEX idx_staff_accounts_department_id ON staff_accounts (department_id);

-- Vòng departments ↔ staff_accounts: khóa ngoại trưởng phòng thêm sau khi có bảng cán bộ.
ALTER TABLE departments
    ADD CONSTRAINT fk_departments_leader_id FOREIGN KEY (leader_id) REFERENCES staff_accounts (id) ON DELETE SET NULL;

CREATE TABLE citizens (
    id                  bigserial PRIMARY KEY,
    citizen_id_number   varchar(12)  NOT NULL,
    password_hash       varchar(255) NOT NULL,
    must_change_password boolean     NOT NULL,
    full_name           varchar(255) NOT NULL,
    date_of_birth       date         NOT NULL,
    gender              varchar(10)  NOT NULL,
    permanent_address   varchar(500) NOT NULL,
    address             varchar(500),
    phone               varchar(20),
    email               varchar(255) NOT NULL,
    email_notifications boolean      NOT NULL,
    status              varchar(20)  NOT NULL DEFAULT 'active',
    last_login_at       timestamptz,
    created_at          timestamptz,
    updated_at          timestamptz,
    deleted_at          timestamptz,
    CONSTRAINT chk_citizens_cccd CHECK (citizen_id_number ~ '^[0-9]{12}$'),
    CONSTRAINT chk_citizens_gender CHECK (gender IN ('male', 'female', 'other')),
    CONSTRAINT chk_citizens_status CHECK (status IN ('active', 'locked'))
);
CREATE UNIQUE INDEX idx_citizens_cccd_active ON citizens (citizen_id_number) WHERE deleted_at IS NULL;

CREATE TABLE service_types (
    id                   bigserial PRIMARY KEY,
    code                 varchar(50)  NOT NULL,
    name                 varchar(255) NOT NULL,
    description          text,
    requirements         text,
    category_id          bigint       NOT NULL,
    department_id        bigint       NOT NULL,
    processing_time_days bigint       NOT NULL,
    fee                  bigint       NOT NULL,
    form_fields          jsonb        NOT NULL DEFAULT '[]',
    is_active            boolean      NOT NULL,
    created_at           timestamptz,
    updated_at           timestamptz,
    deleted_at           timestamptz,
    CONSTRAINT fk_service_types_category_id FOREIGN KEY (category_id) REFERENCES service_categories (id) ON DELETE RESTRICT,
    CONSTRAINT fk_service_types_department_id FOREIGN KEY (department_id) REFERENCES departments (id) ON DELETE RESTRICT,
    CONSTRAINT chk_service_types_processing_time CHECK (processing_time_days > 0),
    CONSTRAINT chk_service_types_fee CHECK (fee >= 0)
);
CREATE UNIQUE INDEX idx_service_types_code_active ON service_types (code) WHERE deleted_at IS NULL;
CREATE INDEX idx_service_types_category_id ON service_types (category_id);
CREATE INDEX idx_service_types_department_id ON service_types (department_id);

CREATE TABLE service_assignments (
    staff_account_id bigint NOT NULL,
    service_type_id  bigint NOT NULL,
    created_at       timestamptz,
    PRIMARY KEY (staff_account_id, service_type_id),
    CONSTRAINT fk_service_assignments_staff_account_id FOREIGN KEY (staff_account_id) REFERENCES staff_accounts (id) ON DELETE CASCADE,
    CONSTRAINT fk_service_assignments_service_type_id FOREIGN KEY (service_type_id) REFERENCES service_types (id) ON DELETE CASCADE
);
CREATE INDEX idx_service_assignments_service_type_id ON service_assignments (service_type_id);

-- Số thứ tự trong mã hồ sơ HS-YYYYMMDD-000123, an toàn khi nhiều người nộp cùng lúc.
CREATE SEQUENCE application_code_seq;

CREATE TABLE applications (
    id               bigserial PRIMARY KEY,
    code             varchar(30) NOT NULL,
    citizen_id       bigint      NOT NULL,
    service_type_id  bigint      NOT NULL,
    department_id    bigint      NOT NULL,
    assignee_id      bigint,
    status           varchar(30) NOT NULL DEFAULT 'received',
    form_data        jsonb       NOT NULL DEFAULT '{}',
    result_note      text,
    rejection_reason text,
    submitted_at     timestamptz NOT NULL,
    decided_at       timestamptz,
    returned_at      timestamptz,
    created_at       timestamptz,
    updated_at       timestamptz,
    deleted_at       timestamptz,
    CONSTRAINT fk_applications_citizen_id FOREIGN KEY (citizen_id) REFERENCES citizens (id) ON DELETE RESTRICT,
    CONSTRAINT fk_applications_service_type_id FOREIGN KEY (service_type_id) REFERENCES service_types (id) ON DELETE RESTRICT,
    CONSTRAINT fk_applications_department_id FOREIGN KEY (department_id) REFERENCES departments (id) ON DELETE RESTRICT,
    CONSTRAINT fk_applications_assignee_id FOREIGN KEY (assignee_id) REFERENCES staff_accounts (id) ON DELETE SET NULL,
    CONSTRAINT fk_applications_status FOREIGN KEY (status) REFERENCES application_statuses (code) ON DELETE RESTRICT,
    CONSTRAINT chk_applications_rejection_reason CHECK (status <> 'rejected' OR rejection_reason IS NOT NULL)
);
CREATE UNIQUE INDEX idx_applications_code ON applications (code);
CREATE INDEX idx_applications_citizen_submitted ON applications (citizen_id, submitted_at DESC);
CREATE INDEX idx_applications_service_type_id ON applications (service_type_id);
CREATE INDEX idx_applications_department_status ON applications (department_id, status);
CREATE INDEX idx_applications_assignee_status ON applications (assignee_id, status);

CREATE TABLE application_documents (
    id               bigserial PRIMARY KEY,
    application_id   bigint       NOT NULL,
    staff_account_id bigint,
    kind             varchar(20)  NOT NULL,
    file_name        varchar(255) NOT NULL,
    storage_path     varchar(500) NOT NULL,
    mime_type        varchar(100) NOT NULL,
    size_bytes       bigint       NOT NULL,
    created_at       timestamptz,
    CONSTRAINT fk_application_documents_application_id FOREIGN KEY (application_id) REFERENCES applications (id) ON DELETE CASCADE,
    CONSTRAINT fk_application_documents_staff_account_id FOREIGN KEY (staff_account_id) REFERENCES staff_accounts (id) ON DELETE RESTRICT,
    CONSTRAINT chk_application_documents_kind CHECK (kind IN ('submission', 'supplement', 'response')),
    -- Chỉ tài liệu phản hồi do cán bộ tải lên; tài liệu nộp / bổ sung là của công dân chủ hồ sơ.
    CONSTRAINT chk_application_documents_uploader CHECK ((kind = 'response') = (staff_account_id IS NOT NULL))
);
CREATE INDEX idx_application_documents_application_id ON application_documents (application_id);

CREATE TABLE application_histories (
    id               bigserial PRIMARY KEY,
    application_id   bigint      NOT NULL,
    staff_account_id bigint,
    recipient_id     bigint,
    action           varchar(30) NOT NULL,
    from_status      varchar(30),
    to_status        varchar(30),
    note             text,
    created_at       timestamptz,
    CONSTRAINT fk_application_histories_application_id FOREIGN KEY (application_id) REFERENCES applications (id) ON DELETE CASCADE,
    CONSTRAINT fk_application_histories_staff_account_id FOREIGN KEY (staff_account_id) REFERENCES staff_accounts (id) ON DELETE RESTRICT,
    CONSTRAINT fk_application_histories_recipient_id FOREIGN KEY (recipient_id) REFERENCES staff_accounts (id) ON DELETE RESTRICT,
    CONSTRAINT fk_application_histories_from_status FOREIGN KEY (from_status) REFERENCES application_statuses (code) ON DELETE RESTRICT,
    CONSTRAINT fk_application_histories_to_status FOREIGN KEY (to_status) REFERENCES application_statuses (code) ON DELETE RESTRICT,
    CONSTRAINT chk_application_histories_action CHECK (action IN ('submit', 'forward', 'request_supplement', 'supplement',
        'approve', 'reject', 'return_result', 'upload_response')),
    -- Công dân thao tác (submit, supplement) thì không có cán bộ; mọi thao tác khác phải có cán bộ.
    CONSTRAINT chk_application_histories_actor CHECK ((action IN ('submit', 'supplement')) = (staff_account_id IS NULL)),
    -- forward bắt buộc có người nhận; submit có thể có (cán bộ được tự giao); thao tác khác thì không.
    CONSTRAINT chk_application_histories_recipient CHECK (CASE action
        WHEN 'forward' THEN recipient_id IS NOT NULL
        WHEN 'submit' THEN true
        ELSE recipient_id IS NULL END)
);
CREATE INDEX idx_application_histories_timeline ON application_histories (application_id, created_at);
CREATE INDEX idx_application_histories_staff_account_id ON application_histories (staff_account_id);
CREATE INDEX idx_application_histories_recipient_id ON application_histories (recipient_id);

CREATE TABLE notifications (
    id             bigserial PRIMARY KEY,
    citizen_id     bigint       NOT NULL,
    application_id bigint,
    type           varchar(30)  NOT NULL,
    title          varchar(255) NOT NULL,
    body           text         NOT NULL,
    read_at        timestamptz,
    emailed_at     timestamptz,
    created_at     timestamptz,
    CONSTRAINT fk_notifications_citizen_id FOREIGN KEY (citizen_id) REFERENCES citizens (id) ON DELETE CASCADE,
    CONSTRAINT fk_notifications_application_id FOREIGN KEY (application_id) REFERENCES applications (id) ON DELETE CASCADE,
    CONSTRAINT chk_notifications_type CHECK (type IN ('received', 'supplement_required', 'approved', 'rejected'))
);
CREATE INDEX idx_notifications_citizen_created ON notifications (citizen_id, created_at DESC);
CREATE INDEX idx_notifications_unread ON notifications (citizen_id) WHERE read_at IS NULL;

-- Không có khóa ngoại tới tài khoản: log vẫn đọc được (actor_name) khi tài khoản đã bị xóa.
CREATE TABLE activity_logs (
    id          bigserial PRIMARY KEY,
    actor_type  varchar(20),
    actor_id    bigint,
    actor_name  varchar(255),
    action      varchar(50) NOT NULL,
    entity_type varchar(50),
    entity_id   bigint,
    description text        NOT NULL,
    ip_address  varchar(45),
    created_at  timestamptz,
    CONSTRAINT chk_activity_logs_actor_type CHECK (actor_type IN ('citizen', 'staff'))
);
CREATE INDEX idx_activity_logs_actor ON activity_logs (actor_type, actor_id);
CREATE INDEX idx_activity_logs_action ON activity_logs (action);
CREATE INDEX idx_activity_logs_created_at ON activity_logs (created_at);
