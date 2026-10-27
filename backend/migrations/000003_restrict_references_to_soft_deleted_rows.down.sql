-- Trả lại hành vi ON DELETE cũ của migration 000001.
ALTER TABLE departments
    DROP CONSTRAINT fk_departments_leader_id,
    ADD CONSTRAINT fk_departments_leader_id FOREIGN KEY (leader_id) REFERENCES staff_accounts (id) ON DELETE SET NULL;

ALTER TABLE service_assignments
    DROP CONSTRAINT fk_service_assignments_staff_account_id,
    ADD CONSTRAINT fk_service_assignments_staff_account_id FOREIGN KEY (staff_account_id) REFERENCES staff_accounts (id) ON DELETE CASCADE;

ALTER TABLE service_assignments
    DROP CONSTRAINT fk_service_assignments_service_type_id,
    ADD CONSTRAINT fk_service_assignments_service_type_id FOREIGN KEY (service_type_id) REFERENCES service_types (id) ON DELETE CASCADE;

ALTER TABLE applications
    DROP CONSTRAINT fk_applications_assignee_id,
    ADD CONSTRAINT fk_applications_assignee_id FOREIGN KEY (assignee_id) REFERENCES staff_accounts (id) ON DELETE SET NULL;

ALTER TABLE application_documents
    DROP CONSTRAINT fk_application_documents_application_id,
    ADD CONSTRAINT fk_application_documents_application_id FOREIGN KEY (application_id) REFERENCES applications (id) ON DELETE CASCADE;

ALTER TABLE application_histories
    DROP CONSTRAINT fk_application_histories_application_id,
    ADD CONSTRAINT fk_application_histories_application_id FOREIGN KEY (application_id) REFERENCES applications (id) ON DELETE CASCADE;

ALTER TABLE notifications
    DROP CONSTRAINT fk_notifications_citizen_id,
    ADD CONSTRAINT fk_notifications_citizen_id FOREIGN KEY (citizen_id) REFERENCES citizens (id) ON DELETE CASCADE;

ALTER TABLE notifications
    DROP CONSTRAINT fk_notifications_application_id,
    ADD CONSTRAINT fk_notifications_application_id FOREIGN KEY (application_id) REFERENCES applications (id) ON DELETE CASCADE;
