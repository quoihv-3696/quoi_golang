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

// Get trả hồ sơ của current (công dân middleware vừa đọc lại trong request này) kèm các hồ sơ đã nộp.
func (s *CitizenProfileService) Get(ctx context.Context, current *models.Citizen) (*Profile, error) {
	count, err := s.store.Applications.CountByCitizen(ctx, current.ID)
	if err != nil {
		return nil, err
	}
	recent, err := s.store.Applications.RecentByCitizen(ctx, current.ID, recentApplicationsLimit)
	if err != nil {
		return nil, err
	}
	return &Profile{Citizen: current, ApplicationsCount: count, RecentApplications: recent}, nil
}

// Update sửa thông tin cá nhân của current như admin sửa công dân (PUT thay toàn bộ, bắt buộc updated_at). Gửi
// citizen_id_number khác số đang lưu → 422; gửi đúng số cũ, chuỗi rỗng hoặc null thì bỏ qua.
func (s *CitizenProfileService) Update(ctx context.Context, current *models.Citizen, req dto.UpdateProfileRequest) (*Profile, error) {
	var rejected map[string]string
	if req.CitizenIDNumber != nil {
		if n := strings.TrimSpace(*req.CitizenIDNumber); n != "" && n != current.CitizenIDNumber {
			rejected = map[string]string{"citizen_id_number": msgCitizenIDReadOnly}
		}
	}
	// Đọc hồ sơ đã nộp trước khi lưu (sửa thông tin không đổi chúng): lưu xong không còn bước nào lỗi được, client
	// không nhận 500 cho lần sửa đã lưu rồi gửi lại thành 409 stale_update.
	profile, err := s.Get(ctx, current)
	if err != nil {
		return nil, err
	}
	citizen, err := updateCitizen(ctx, s.store, citizenUpdate{id: current.ID, req: req.UpdateCitizenRequest,
		rejected: rejected, staleMsg: msgProfileChanged}, s.now())
	if err != nil {
		return nil, err
	}
	logCitizen(ctx, s.activity, models.ActionCitizenUpdate, citizen, "Công dân tự sửa hồ sơ %s (CCCD %s)")
	profile.Citizen = citizen
	return profile, nil
}
