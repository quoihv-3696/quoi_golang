package services

import (
	"context"
	"strings"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

const (
	msgProfileChanged    = "Thông tin của bạn vừa được thay đổi ở nơi khác, vui lòng tải lại trang rồi sửa lại"
	msgCitizenIDReadOnly = "Không được đổi số CCCD"
	// recentApplicationsLimit là số hồ sơ mới nhất hiện ở trang hồ sơ; danh sách đầy đủ ở /me/applications.
	recentApplicationsLimit = 5
)

// Profile là hồ sơ công dân kèm tổng số hồ sơ đã nộp và các hồ sơ mới nhất.
type Profile struct {
	Citizen            *models.Citizen
	ApplicationsCount  int64
	RecentApplications []repository.ApplicationRow
}

// CitizenProfileService để công dân xem / tự sửa hồ sơ của chính mình (route /me/profile). Luôn làm trên tài khoản
// đang đăng nhập, không nhận id từ request.
type CitizenProfileService struct {
	store    *repository.CitizenStore
	activity ActivityRecorder
	now      func() time.Time
}

func NewCitizenProfileService(store *repository.CitizenStore, activity ActivityRecorder) *CitizenProfileService {
	return &CitizenProfileService{store: store, activity: activity, now: time.Now}
}

func (s *CitizenProfileService) Get(ctx context.Context, citizenID uint) (*Profile, error) {
	citizen, err := s.store.Citizens.FindByID(ctx, citizenID)
	if err != nil {
		return nil, notFoundAs(err, msgCitizenNotFound)
	}
	count, err := s.store.Applications.CountByCitizen(ctx, citizenID)
	if err != nil {
		return nil, err
	}
	recent, err := s.store.Applications.RecentByCitizen(ctx, citizenID, recentApplicationsLimit)
	if err != nil {
		return nil, err
	}
	return &Profile{Citizen: citizen, ApplicationsCount: count, RecentApplications: recent}, nil
}

// Update sửa thông tin cá nhân của current như admin sửa công dân (PUT thay toàn bộ, bắt buộc updated_at). Gửi
// citizen_id_number khác số đang lưu → 422; gửi đúng số cũ thì bỏ qua.
func (s *CitizenProfileService) Update(ctx context.Context, current *models.Citizen, req dto.UpdateProfileRequest) (*Profile, error) {
	var rejected map[string]string
	if req.CitizenIDNumber != nil && strings.TrimSpace(*req.CitizenIDNumber) != current.CitizenIDNumber {
		rejected = map[string]string{"citizen_id_number": msgCitizenIDReadOnly}
	}
	citizen, err := updateCitizen(ctx, s.store, citizenUpdate{id: current.ID, req: req.UpdateCitizenRequest,
		rejected: rejected, staleMsg: msgProfileChanged}, s.now())
	if err != nil {
		return nil, err
	}
	logCitizen(ctx, s.activity, models.ActionCitizenUpdate, citizen, "Công dân tự sửa hồ sơ %s (CCCD %s)")
	return s.Get(ctx, current.ID)
}
