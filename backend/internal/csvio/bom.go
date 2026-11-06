package csvio

// BOM là dấu UTF-8 ở đầu file: Excel cần nó để đọc đúng tiếng Việt; file import có hay không đều nhận.
const BOM = "\xEF\xBB\xBF"
