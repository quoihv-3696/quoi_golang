package database

import "github.com/awesome-academy/quoi_golang/backend/internal/formschema"

// Nhóm cư trú (Công an phường) và căn cước (Công an tỉnh, chưa có cán bộ phụ trách).
var demoResidenceIdentityServices = []demoService{
	{code: "CT-TT", name: "Đăng ký thường trú", category: "CT", department: "CAP", days: 7, fee: 20_000, requirements: noteOriginals,
		fields: []formschema.Field{
			textField("address", "Địa chỉ đăng ký thường trú"),
			textField("household_head", "Họ tên chủ hộ"),
			fileField("ct01_form", "Tờ khai thay đổi thông tin cư trú (CT01)"),
			multiple(fileField("residence_proof", "Giấy tờ chứng minh chỗ ở hợp pháp")),
			{Key: "commitment", Label: "Tôi cam đoan thông tin đã khai là đúng sự thật", Type: formschema.TypeCheckbox, Required: true},
		},
		assignees: []string{"staff.congan1"}},
	{code: "CT-TAMTRU", name: "Đăng ký tạm trú", category: "CT", department: "CAP", days: 3, fee: 15_000, requirements: noteOriginals,
		fields: []formschema.Field{
			textField("address", "Địa chỉ tạm trú"),
			dateField("until", "Tạm trú đến ngày"),
			fileField("ct01_form", "Tờ khai thay đổi thông tin cư trú (CT01)"),
			multiple(fileField("residence_proof", "Giấy tờ chứng minh chỗ ở hợp pháp")),
		},
		assignees: []string{"staff.congan1"}},
	{code: "CT-LUUTRU", name: "Thông báo lưu trú", category: "CT", department: "CAP", days: 1,
		fields: []formschema.Field{
			textField("address", "Địa chỉ lưu trú"),
			dateField("from", "Từ ngày"),
			dateField("to", "Đến ngày"),
			withHelp(formschema.Field{Key: "guests", Label: "Thông tin người lưu trú", Type: formschema.TypeTextarea,
				Required: true, MaxLength: ptr(2000)}, "Mỗi dòng một người: họ tên, số định danh cá nhân"),
		},
		assignees: []string{"staff.congan1"}},
	{code: "CT-TAMVANG", name: "Khai báo tạm vắng", category: "CT", department: "CAP", days: 1,
		fields: []formschema.Field{
			textField("destination", "Nơi đến"),
			dateField("from", "Từ ngày"),
			dateField("to", "Đến ngày"),
			fileField("ct01_form", "Tờ khai thay đổi thông tin cư trú (CT01)"),
		},
		assignees: []string{"staff.congan1"}},
	{code: "CT-XACNHAN", name: "Xác nhận thông tin về cư trú", category: "CT", department: "CAP", days: 3,
		fields: []formschema.Field{
			textField("purpose", "Mục đích xác nhận"),
			fileField("ct01_form", "Tờ khai thay đổi thông tin cư trú (CT01)"),
		},
		assignees: []string{"staff.congan1"}},
	{code: "CT-DIEUCHINH", name: "Điều chỉnh thông tin trong Cơ sở dữ liệu về cư trú", category: "CT", department: "CAP", days: 3,
		requirements: noteOriginals,
		fields: []formschema.Field{
			textField("field", "Thông tin cần điều chỉnh"),
			textField("new_value", "Thông tin mới"),
			fileField("ct01_form", "Tờ khai thay đổi thông tin cư trú (CT01)"),
			multiple(fileField("change_proof", "Giấy tờ chứng minh thông tin thay đổi")),
		},
		assignees: []string{"staff.congan1"}},
	{code: "CC-CAP", name: "Cấp thẻ căn cước", category: "CC", department: "CAT", days: 7,
		requirements: "Thông tin công dân được lấy từ Cơ sở dữ liệu quốc gia về dân cư.",
		fields: []formschema.Field{
			selectField("age_group", "Đối tượng", "Từ 14 tuổi trở lên", "Dưới 14 tuổi"),
			withHelp(optional(fileField("birth_certificate", "Giấy khai sinh")), "Chỉ nộp với người dưới 14 tuổi"),
		}},
	{code: "CC-DOI", name: "Cấp đổi thẻ căn cước", category: "CC", department: "CAT", days: 7, fee: 30_000,
		requirements: "Nộp lại thẻ đang dùng khi nhận thẻ mới.",
		fields: []formschema.Field{
			selectField("reason", "Lý do cấp đổi", "Đủ tuổi đổi thẻ", "Thẻ hư hỏng", "Thay đổi thông tin"),
			fileField("current_card", "Ảnh thẻ căn cước / CCCD đang dùng"),
		}},
	{code: "CC-LAI", name: "Cấp lại thẻ căn cước", category: "CC", department: "CAT", days: 7, fee: 50_000,
		fields: []formschema.Field{
			selectField("reason", "Lý do cấp lại", "Bị mất", "Trở lại quốc tịch Việt Nam"),
			fileField("cc01_form", "Tờ khai căn cước (CC01)"),
		}},
	{code: "CC-CMND9", name: "Xác nhận số Chứng minh nhân dân 9 số", category: "CC", department: "CAT", days: 7,
		fields: []formschema.Field{
			textField("old_id_number", "Số CMND 9 số"),
			withHelp(optional(fileField("old_id_card", "Ảnh thẻ CMND 9 số")), "Nộp nếu còn giữ thẻ"),
		}},
}
