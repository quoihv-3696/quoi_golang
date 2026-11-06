package repository

import (
	"context"

	"gorm.io/gorm"
)

// DocumentRef là một dòng application_documents rút gọn cho việc dọn tệp.
type DocumentRef struct {
	ID          uint
	StoragePath string
}

// StorageSweepRepository cung cấp các truy vấn cho job dọn tệp mồ côi. application_documents không có deleted_at:
// hồ sơ xóa mềm vẫn giữ nguyên dòng tài liệu nên tệp của nó vẫn được coi là còn tham chiếu.
type StorageSweepRepository struct {
	db *gorm.DB
}

func NewStorageSweepRepository(db *gorm.DB) *StorageSweepRepository {
	return &StorageSweepRepository{db: db}
}

// ReferencedPaths trả tập các đường dẫn trong paths đang có dòng application_documents trỏ tới.
func (r *StorageSweepRepository) ReferencedPaths(ctx context.Context, paths []string) (map[string]struct{}, error) {
	out := make(map[string]struct{}, len(paths))
	if len(paths) == 0 {
		return out, nil
	}
	var found []string
	err := r.db.WithContext(ctx).Table("application_documents").Distinct("storage_path").
		Where("storage_path IN ?", paths).Pluck("storage_path", &found).Error
	if err != nil {
		return nil, err
	}
	for _, p := range found {
		out[p] = struct{}{}
	}
	return out, nil
}

// DocumentsBefore đọc tối đa limit dòng có id nhỏ hơn beforeID, id giảm dần (keyset, beforeID = 0 nghĩa là từ cuối).
func (r *StorageSweepRepository) DocumentsBefore(ctx context.Context, beforeID uint, limit int) ([]DocumentRef, error) {
	q := r.db.WithContext(ctx).Table("application_documents").Select("id, storage_path").Order("id DESC").Limit(limit)
	if beforeID > 0 {
		q = q.Where("id < ?", beforeID)
	}
	var rows []DocumentRef
	if err := q.Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}
