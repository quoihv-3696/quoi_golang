package formschema

import "fmt"

// partSet theo dõi các ô tệp đã nhận và ô nào đã được trường file nhận làm của mình.
type partSet struct {
	sent    map[string]bool
	claimed map[string]string // tên ô → key trường đã dùng
	ignored map[string]bool   // ô chỉ được trường file đã tắt nhắc tới: bỏ qua, không lưu, không báo lỗi
	order   []string          // thứ tự ô nhận được, để báo lỗi ô thừa ổn định
}

// newPartSet gom tên ô; ô bị gửi hai lần ghi lỗi vào errs theo tên ô.
func newPartSet(names []string, errs map[string]string) *partSet {
	p := &partSet{sent: map[string]bool{}, claimed: map[string]string{}, ignored: map[string]bool{}}
	for _, n := range names {
		if p.sent[n] {
			errs[n] = "Ô tệp bị gửi nhiều lần"
			continue
		}
		p.sent[n] = true
		p.order = append(p.order, n)
	}
	return p
}

// claim đọc giá trị trường file: một tên ô (chuỗi) hoặc nhiều tên ô (mảng, chỉ khi trường cho nhiều tệp). Trả các ô
// trường dùng hoặc lý do lỗi; required thì cần ít nhất một tệp.
func (p *partSet) claim(f Field, raw any) ([]string, string) {
	refs, reason := fileRefs(f, raw)
	if reason != "" {
		return nil, reason
	}
	if len(refs) == 0 {
		if f.Required {
			return nil, f.Label + " cần ít nhất một tệp đính kèm"
		}
		return nil, ""
	}
	for _, ref := range refs {
		if !p.sent[ref] {
			return nil, fmt.Sprintf("%s trỏ tới ô tệp %q nhưng không có tệp nào được gửi ở ô đó", f.Label, ref)
		}
		if owner, taken := p.claimed[ref]; taken {
			if owner == f.Key {
				return nil, fmt.Sprintf("%s dùng ô tệp %q hai lần", f.Label, ref)
			}
			return nil, fmt.Sprintf("Ô tệp %q đã được trường %q dùng, mỗi tệp chỉ thuộc một trường", ref, owner)
		}
		p.claimed[ref] = f.Key
	}
	return refs, ""
}

// reportUnclaimed báo lỗi theo tên ô cho mọi ô tệp không trường nào dùng.
func (p *partSet) reportUnclaimed(errs map[string]string) {
	for _, n := range p.order {
		if _, ok := p.claimed[n]; !ok && !p.ignored[n] {
			errs[n] = "Tệp này không thuộc trường nào của biểu mẫu, hãy gán vào trường file hoặc bỏ đi"
		}
	}
}

// ignore đánh dấu các ô mà trường file đã tắt nhắc tới (giá trị của trường đã tắt bị bỏ như mọi trường khác); đọc lỏng,
// không báo lỗi định dạng. Ô mà trường đang bật cũng dùng vẫn được trường đó nhận.
func (p *partSet) ignore(raw any) {
	switch v := raw.(type) {
	case string:
		p.ignored[v] = true
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				p.ignored[s] = true
			}
		}
	}
}

// fileRefs đọc danh sách tên ô từ giá trị JSON của trường file; null / "" / [] là chưa chọn tệp.
func fileRefs(f Field, raw any) ([]string, string) {
	switch v := raw.(type) {
	case nil:
		return nil, ""
	case string:
		if v == "" {
			return nil, ""
		}
		return []string{v}, ""
	case []any:
		if len(v) == 0 {
			return nil, ""
		}
		if !f.Multiple {
			return nil, f.Label + " chỉ nhận một tệp, hãy ghi tên một ô tệp thay vì mảng"
		}
		refs := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok || s == "" {
				return nil, f.Label + " phải là danh sách tên ô tệp"
			}
			refs = append(refs, s)
		}
		return refs, ""
	}
	return nil, f.Label + " phải là tên ô tệp (vd. \"file_1\")" + multipleHint(f)
}

func multipleHint(f Field) string {
	if f.Multiple {
		return " hoặc danh sách tên ô tệp"
	}
	return ""
}
