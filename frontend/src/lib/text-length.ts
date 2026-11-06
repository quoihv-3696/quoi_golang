// Đếm và trim ghi chú đúng như server: server trim bằng Go strings.TrimSpace rồi đếm theo ký tự Unicode (rune).

// Ghi chú / lý do / tin nhắn tối đa 2000 ký tự (sau trim), cả phía công dân lẫn cán bộ.
export const NOTE_MAX = 2000;

// Khoảng trắng của Go unicode.IsSpace. Khác JS trim(): Go bỏ U+0085 (NEL) mà JS giữ; JS bỏ U+FEFF (BOM) mà Go giữ.
const GO_SPACE = "\\t\\n\\v\\f\\r \\u0085\\u00A0\\u1680\\u2000-\\u200A\\u2028\\u2029\\u202F\\u205F\\u3000";
const GO_TRIM = new RegExp(`^[${GO_SPACE}]+|[${GO_SPACE}]+$`, "g");

// goTrimSpace bỏ khoảng trắng đầu / cuối như Go strings.TrimSpace (thứ server lưu và đếm).
export const goTrimSpace = (text: string) => text.replace(GO_TRIM, "");

// runeCount đếm như server: trên chuỗi đã trim, theo ký tự Unicode (emoji / chữ ngoài BMP tính 1, không phải 2 đơn vị
// UTF-16).
export const runeCount = (text: string) => [...goTrimSpace(text)].length;
