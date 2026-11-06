package dto

// UploadLimitsResponse là giới hạn tệp đính kèm hiện hành của server, để client lấy thay vì ghi cứng.
type UploadLimitsResponse struct {
	// MaxFileBytes là dung lượng tối đa một tệp (MAX_UPLOAD_MB).
	MaxFileBytes int64 `json:"max_file_bytes" example:"10485760"`
	// MaxFiles là số tệp tối đa mỗi lần nộp / bổ sung hồ sơ.
	MaxFiles int `json:"max_files" example:"10"`
	// AllowedTypes là các MIME type được nhận (kiểm theo nội dung tệp), đã sắp xếp.
	AllowedTypes []string `json:"allowed_types" example:"application/pdf,image/jpeg,image/png"`
}
