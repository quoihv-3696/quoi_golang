-- Dấu mốc "đã chạy digest hồ sơ tồn đọng của ngày này" (ngày theo giờ Việt Nam). Lượt chạy chèn dòng này TRONG transaction
-- cùng các event digest.created: nhiều instance cùng tick thì chỉ một bên chèn được, lượt lỗi rollback thì không còn dòng
-- nào và tick sau chạy bù.
CREATE TABLE digest_runs (
    run_date      date PRIMARY KEY,
    started_at    timestamptz NOT NULL DEFAULT now(),
    manager_count int NOT NULL DEFAULT 0,
    item_count    int NOT NULL DEFAULT 0
);
