// Mã trạng thái hồ sơ theo vòng đời, khớp dữ liệu seed bảng application_statuses (SeedStatuses).
export const APPLICATION_STATUSES = ["received", "processing", "supplement_required", "approved", "rejected"] as const;
export type ApplicationStatus = (typeof APPLICATION_STATUSES)[number];

// Nhãn trạng thái: nguồn duy nhất cho huy hiệu trạng thái và các bộ lọc trạng thái, đổi nhãn chỉ sửa ở đây.
export const APPLICATION_STATUS_LABELS: Record<ApplicationStatus, string> = {
  received: "Đã tiếp nhận",
  processing: "Đang xử lý",
  supplement_required: "Yêu cầu bổ sung",
  approved: "Đã duyệt",
  rejected: "Bị từ chối",
};
