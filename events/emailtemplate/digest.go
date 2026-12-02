package emailtemplate

import "time"

// vnZone là múi giờ Việt Nam (UTC+7, không có giờ mùa hè) nên dùng FixedZone, khỏi phụ thuộc tzdata của máy chạy.
var vnZone = time.FixedZone("ICT", 7*3600)

// DigestItemData là một hồ sơ tồn đọng trong email digest.
type DigestItemData struct {
	Code           string
	URL            string // link chi tiết hồ sơ
	ServiceName    string
	StatusName     string
	AssigneeName   string // rỗng = chưa giao
	LastActivityAt time.Time
	DaysStale      int
}

// DigestData là dữ liệu email digest hồ sơ tồn đọng cho một manager. Total có thể lớn hơn len(Items) (digest cắt bớt).
type DigestData struct {
	FullName       string
	DepartmentName string
	RunDate        time.Time // ngày chạy digest; chỉ lấy ngày
	StaleDays      int
	Total          int
	ListURL        string // link danh sách hồ sơ trang quản trị
	Items          []DigestItemData
}

// digestItemView là dòng đã định dạng sẵn cho template (giờ Việt Nam, "Chưa giao").
type digestItemView struct {
	Code, URL, ServiceName, StatusName, Assignee, LastActivity string
	DaysStale                                                  int
}

type digestView struct {
	FullName, DepartmentName, RunDate, ListURL string
	StaleDays, Total, More                     int
	Items                                      []digestItemView
}

const (
	unassignedLabel = "Chưa giao"
	dateLayout      = "02/01/2006"
	dateTimeLayout  = "02/01/2006 15:04"
)

// FormatDigestDate định dạng ngày dd/mm/yyyy (dùng chung cho tiêu đề email và nội dung).
func FormatDigestDate(t time.Time) string { return t.Format(dateLayout) }

func newDigestView(d DigestData) digestView {
	v := digestView{
		FullName: d.FullName, DepartmentName: d.DepartmentName, RunDate: FormatDigestDate(d.RunDate),
		ListURL: d.ListURL, StaleDays: d.StaleDays, Total: d.Total, More: max(d.Total-len(d.Items), 0),
		Items: make([]digestItemView, 0, len(d.Items)),
	}
	for _, it := range d.Items {
		assignee := it.AssigneeName
		if assignee == "" {
			assignee = unassignedLabel
		}
		v.Items = append(v.Items, digestItemView{
			Code: it.Code, URL: it.URL, ServiceName: it.ServiceName, StatusName: it.StatusName, Assignee: assignee,
			LastActivity: it.LastActivityAt.In(vnZone).Format(dateTimeLayout), DaysStale: it.DaysStale,
		})
	}
	return v
}

// Digest dựng email digest hồ sơ tồn đọng buổi sáng cho một manager. Trả (html, text).
func Digest(d DigestData) (string, string, error) {
	return render("digest", newDigestView(d))
}
