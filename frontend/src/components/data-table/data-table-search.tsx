"use client";

import { Search } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { Input } from "@/components/ui/input";
import { useTableSearchParams } from "@/hooks/use-table-search-params";
import { cn } from "@/lib/utils";

const DEBOUNCE_MS = 400;

type DataTableSearchProps = {
  placeholder?: string;
  // Tên tham số trên URL và query string gửi API.
  param?: string;
  // Lớp bổ sung cho ô nhập (vd. cao hơn ở hero) và cho khung bao ngoài (vd. rộng hơn max-w-xs mặc định).
  className?: string;
  wrapperClassName?: string;
};

// Ô tìm kiếm ghi vào URL (?q=) sau khi người dùng ngừng gõ, để không gọi API theo từng phím.
export function DataTableSearch({
  placeholder = "Tìm kiếm…",
  param = "q",
  className,
  wrapperClassName,
}: DataTableSearchProps) {
  const { get, setParams } = useTableSearchParams();
  const current = get(param);
  const [text, setText] = useState(current);
  const [seen, setSeen] = useState(current);
  const [written, setWritten] = useState<string | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  // Timer chạy sau 400ms nên phải dùng URL và setParams mới nhất, không dùng bản lúc gõ phím
  // (kẻo ghi đè bộ lọc / trang vừa đổi trong lúc chờ).
  const latest = useRef({ urlValue: current, setParams });
  useEffect(() => {
    latest.current = { urlValue: current, setParams };
  });

  // URL đổi từ bên ngoài (Back/Forward, bấm link) thì hiện lại giá trị trên URL.
  // URL đổi do chính ô này ghi thì giữ nguyên chữ người dùng có thể đang gõ tiếp.
  if (current !== seen) {
    setSeen(current);
    if (current === written) setWritten(null);
    else setText(current);
  }

  useEffect(() => () => clearTimeout(timer.current), []);

  function handleChange(value: string) {
    setText(value);
    clearTimeout(timer.current);
    timer.current = setTimeout(() => {
      const next = value.trim();
      if (next === latest.current.urlValue) return; // gõ rồi xóa về đúng giá trị cũ: không cần ghi URL
      setWritten(next);
      latest.current.setParams({ [param]: next });
    }, DEBOUNCE_MS);
  }

  return (
    <div className={cn("relative w-full max-w-xs", wrapperClassName)}>
      <Search className="text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2" />
      <Input
        type="search"
        value={text}
        onChange={(event) => handleChange(event.target.value)}
        placeholder={placeholder}
        className={cn("pl-8", className)}
        aria-label={placeholder}
      />
    </div>
  );
}
