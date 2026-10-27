-- staff_accounts, citizens, service_types, applications chỉ bị xóa mềm (UPDATE deleted_at): ON DELETE CASCADE / SET NULL
-- không bao giờ chạy, nên không được dựa vào chúng để dọn tham chiếu. Dọn ở service, trong cùng transaction với
-- thao tác xóa (quy tắc từng bảng: docs/database-erd.md, mục "Xóa mềm và tham chiếu").
-- Mọi khóa ngoại trỏ tới các bảng này chuyển sang RESTRICT: DELETE thô nhầm bị chặn thay vì âm thầm xóa / gỡ dữ liệu.
ALTER TABLE departments
    DROP CONSTRAINT fk_departments_leader_id,
    ADD CONSTRAINT fk_departments_leader_id FOREIGN KEY (leader_id) REFERENCES staff_accounts (id) ON DELETE RESTRICT;

ALTER TABLE service_assignments
    DROP CONSTRAINT fk_service_assignments_staff_account_id,
    ADD CONSTRAINT fk_service_assignments_staff_account_id FOREIGN KEY (staff_account_id) REFERENCES staff_accounts (id) ON DELETE RESTRICT;

ALTER TABLE service_assignments
    DROP CONSTRAINT fk_service_assignments_service_type_id,
    ADD CONSTRAINT fk_service_assignments_service_type_id FOREIGN KEY (service_type_id) REFERENCES service_types (id) ON DELETE RESTRICT;

ALTER TABLE applications
    DROP CONSTRAINT fk_applications_assignee_id,
    ADD CONSTRAINT fk_applications_assignee_id FOREIGN KEY (assignee_id) REFERENCES staff_accounts (id) ON DELETE RESTRICT;

ALTER TABLE application_documents
    DROP CONSTRAINT fk_application_documents_application_id,
    ADD CONSTRAINT fk_application_documents_application_id FOREIGN KEY (application_id) REFERENCES applications (id) ON DELETE RESTRICT;

ALTER TABLE application_histories
    DROP CONSTRAINT fk_application_histories_application_id,
    ADD CONSTRAINT fk_application_histories_application_id FOREIGN KEY (application_id) REFERENCES applications (id) ON DELETE RESTRICT;

ALTER TABLE notifications
    DROP CONSTRAINT fk_notifications_citizen_id,
    ADD CONSTRAINT fk_notifications_citizen_id FOREIGN KEY (citizen_id) REFERENCES citizens (id) ON DELETE RESTRICT;

ALTER TABLE notifications
    DROP CONSTRAINT fk_notifications_application_id,
    ADD CONSTRAINT fk_notifications_application_id FOREIGN KEY (application_id) REFERENCES applications (id) ON DELETE RESTRICT;
