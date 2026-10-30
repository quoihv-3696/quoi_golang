package database

import "github.com/awesome-academy/quoi_golang/backend/internal/formschema"

// Nhóm tư pháp - hộ tịch (Sở Tư pháp chưa có cán bộ, Phòng Tư pháp - Hộ tịch), giao thông - xuất nhập cảnh và điện
// lực (phòng DL chưa có trưởng phòng).
var demoJusticeTransportPowerServices = []demoService{
	{code: "TP-LLTP", name: "Cấp Phiếu lý lịch tư pháp", category: "TP", department: "STP", days: 10, fee: 200_000,
		fields: []formschema.Field{
			selectField("form_type", "Loại phiếu", "Phiếu số 1", "Phiếu số 2"),
			textField("purpose", "Mục đích sử dụng"),
			fileField("request_form", "Tờ khai yêu cầu cấp Phiếu lý lịch tư pháp"),
			idCardCopy,
		}},
	{code: "TP-KHAISINH", name: "Đăng ký khai sinh", category: "TP", department: "TPHT", days: 1, requirements: noteOriginals,
		fields: []formschema.Field{
			textField("child_name", "Họ tên trẻ"),
			dateField("birth_date", "Ngày sinh"),
			selectField("gender", "Giới tính", "Nam", "Nữ"),
			textField("birth_place", "Nơi sinh"),
			// Trường đã tắt: giữ định nghĩa để bật lại, không hiện trên form nộp mới.
			{Key: "birth_weight", Label: "Cân nặng khi sinh (kg)", Type: formschema.TypeNumber, Min: ptr(0.5), Max: ptr(7.0),
				Active: ptr(false)},
			fileField("request_form", "Tờ khai đăng ký khai sinh"),
			fileField("birth_notice", "Giấy chứng sinh"),
			idCardCopy,
		},
		assignees: []string{"staff.tuphap1", "staff.tuphap2"}},
	{code: "TP-KHAITU", name: "Đăng ký khai tử", category: "TP", department: "TPHT", days: 1, requirements: noteOriginals,
		fields: []formschema.Field{
			textField("deceased_name", "Họ tên người mất"),
			dateField("death_date", "Ngày mất"),
			textField("relationship", "Quan hệ với người mất"),
			fileField("request_form", "Tờ khai đăng ký khai tử"),
			fileField("death_notice", "Giấy báo tử"),
			idCardCopy,
		},
		assignees: []string{"staff.tuphap1", "staff.tuphap2"}},
	{code: "GT-DKXE", name: "Đăng ký xe lần đầu", category: "GT", department: "CAP", days: 2, fee: 150_000, requirements: noteOriginals,
		fields: []formschema.Field{
			selectField("vehicle_type", "Loại xe", "Xe máy", "Ô tô"),
			textField("engine_number", "Số máy"),
			textField("chassis_number", "Số khung"),
			fileField("registration_form", "Giấy khai đăng ký xe"),
			multiple(fileField("origin_documents", "Chứng từ nguồn gốc xe")),
			fileField("registration_fee_receipt", "Chứng từ lệ phí trước bạ"),
		},
		assignees: []string{"staff.congan1"}},
	{code: "GT-HOCHIEU", name: "Cấp hộ chiếu phổ thông", category: "GT", department: "XNC", days: 8, fee: 200_000,
		fields: []formschema.Field{
			selectField("request_type", "Hình thức", "Cấp lần đầu", "Cấp lại"),
			fileField("tk01_form", "Tờ khai đề nghị cấp hộ chiếu (TK01)"),
			withHelp(fileField("portrait_photo", "Ảnh chân dung"), "Ảnh 4x6, nền trắng, chụp không quá 6 tháng"),
		}},
	{code: "EVN-CAPMOI", name: "Cấp điện mới", category: "EVN", department: "DL", days: 3,
		fields: []formschema.Field{
			textField("address", "Địa chỉ sử dụng điện"),
			selectField("purpose", "Mục đích sử dụng", "Sinh hoạt", "Kinh doanh"),
			fileField("request_form", "Giấy đề nghị mua điện"),
			fileField("residence_proof", "Giấy tờ chứng minh chỗ ở"),
			idCardCopy,
		},
		assignees: []string{"staff.dienluc1", "staff.dienluc2"}},
	{code: "EVN-CHUTHE", name: "Thay đổi chủ thể hợp đồng mua bán điện", category: "EVN", department: "DL", days: 3,
		fields: []formschema.Field{
			textField("contract_number", "Mã khách hàng"),
			textField("new_owner", "Họ tên chủ thể mới"),
			fileField("request_form", "Giấy đề nghị thay đổi"),
			fileField("residence_proof", "Giấy tờ chứng minh chỗ ở của chủ thể mới"),
		},
		assignees: []string{"staff.dienluc1", "staff.dienluc2"}},
	{code: "EVN-THONGTIN", name: "Thay đổi thông tin hợp đồng mua bán điện", category: "EVN", department: "DL", days: 3,
		fields: []formschema.Field{
			textField("contract_number", "Mã khách hàng"),
			textField("change", "Nội dung thay đổi"),
			fileField("request_form", "Giấy đề nghị thay đổi thông tin"),
		},
		assignees: []string{"staff.dienluc1", "staff.dienluc2"}},
	{code: "EVN-CONGSUAT", name: "Thay đổi công suất sử dụng điện", category: "EVN", department: "DL", days: 3,
		fields: []formschema.Field{
			textField("contract_number", "Mã khách hàng"),
			{Key: "capacity_kw", Label: "Công suất mới (kW)", Type: formschema.TypeNumber, Required: true, Min: ptr(0.1), Max: ptr(2000.0)},
			fileField("request_form", "Giấy đề nghị thay đổi công suất"),
		},
		assignees: []string{"staff.dienluc1", "staff.dienluc2"}},
	{code: "EVN-TAMNGUNG", name: "Tạm ngừng cấp điện", category: "EVN", department: "DL", days: 1,
		fields: []formschema.Field{
			textField("contract_number", "Mã khách hàng"),
			dateField("from", "Ngừng từ ngày"),
			fileField("request_form", "Giấy đề nghị tạm ngừng cấp điện"),
		},
		assignees: []string{"staff.dienluc1", "staff.dienluc2"}},
	{code: "EVN-TROLAI", name: "Cấp điện trở lại", category: "EVN", department: "DL", days: 1,
		fields: []formschema.Field{
			textField("contract_number", "Mã khách hàng"),
			fileField("request_form", "Giấy đề nghị cấp điện trở lại"),
		},
		assignees: []string{"staff.dienluc1", "staff.dienluc2"}},
}
