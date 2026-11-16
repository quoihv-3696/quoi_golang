import { DataTableSearch } from "@/components/data-table/data-table-search";

// Băng giới thiệu đầu trang chủ: h1 duy nhất của trang và ô tìm dịch vụ duy nhất (ghi ?q= lên URL).
// DataTableSearch đọc URL (useSearchParams) nên nơi dùng phải bọc trong Suspense.
export function HomeHero() {
  return (
    <section className="bg-primary-soft border-primary-border flex flex-col gap-4 rounded-2xl border p-6 sm:p-8">
      <div className="flex flex-col gap-2">
        <h1 className="text-primary-soft-foreground text-2xl font-semibold sm:text-3xl">Dịch vụ công trực tuyến</h1>
        <p className="text-muted-foreground max-w-2xl">
          Tra cứu thủ tục, giấy tờ cần chuẩn bị, thời hạn giải quyết và lệ phí. Đăng nhập bằng số CCCD để nộp và theo
          dõi hồ sơ.
        </p>
      </div>
      <DataTableSearch
        placeholder="Tìm dịch vụ theo tên hoặc mã…"
        className="bg-card h-11 text-base md:text-base"
        wrapperClassName="max-w-xl"
      />
    </section>
  );
}
