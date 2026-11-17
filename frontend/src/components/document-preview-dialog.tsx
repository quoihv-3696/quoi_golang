"use client";

import { Download, LoaderCircle } from "lucide-react";
import { useEffect, useState } from "react";

import { ImageViewer } from "@/components/image-viewer";
import { buttonVariants } from "@/components/ui/button";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import type { AccessTokenManager } from "@/lib/access-token-manager";
import { fetchDocumentBlob, type PreviewType } from "@/lib/document-preview";

type PreviewState = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; url: string };

// Tải tài liệu thành blob: URL để hiển thị; thu hồi URL (giải phóng bộ nhớ) và hủy request khi đóng popup.
function useDocumentObjectUrl(manager: AccessTokenManager, url: string, type: PreviewType): PreviewState {
  const [state, setState] = useState<PreviewState>({ status: "loading" });
  useEffect(() => {
    const controller = new AbortController();
    let objectUrl: string | undefined;
    fetchDocumentBlob(manager, url, type, controller.signal).then(
      (blob) => {
        if (controller.signal.aborted) return;
        objectUrl = URL.createObjectURL(blob);
        setState({ status: "ready", url: objectUrl });
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        setState({ status: "error", message: err instanceof Error ? err.message : "Chưa xem trước được tệp." });
      },
    );
    return () => {
      controller.abort();
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, [manager, url, type]);
  return state;
}

function Notice({ children }: { children: React.ReactNode }) {
  return (
    <div className="text-muted-foreground flex flex-1 flex-col items-center justify-center gap-2 text-center">
      {children}
    </div>
  );
}

function PreviewBody({ state, type, fileName }: { state: PreviewState; type: PreviewType; fileName: string }) {
  if (state.status === "loading") {
    return (
      <Notice>
        <LoaderCircle className="size-6 animate-spin" />
        Đang tải tệp…
      </Notice>
    );
  }
  if (state.status === "error") return <Notice>{state.message}</Notice>;
  if (type !== "application/pdf") return <ImageViewer src={state.url} alt={fileName} />;
  // Chrome Android không hiển thị PDF trong trang (pdfViewerEnabled = false): mời tải về thay vì để khung trắng.
  if (navigator.pdfViewerEnabled === false) {
    return <Notice>Trình duyệt này không xem trước được PDF. Hãy tải tệp về để xem.</Notice>;
  }
  // Không đặt sandbox: Chrome chặn trình xem PDF trong iframe sandbox. An toàn vì blob luôn mang kiểu application/pdf
  // (gắn ở fetchDocumentBlob) nên trình duyệt chỉ mở bằng trình xem PDF, không chạy như trang HTML.
  return <iframe src={state.url} title={fileName} className="min-h-0 flex-1 rounded-md border" />;
}

type DocumentPreviewDialogProps = {
  // URL API tải tài liệu (phía công dân và phía cán bộ khác nhau) và manager của phiên tương ứng (gắn Bearer).
  manager: AccessTokenManager;
  url: string;
  type: PreviewType;
  fileName: string;
  onClose: () => void;
};

// Popup xem trước tài liệu hồ sơ (PDF / ảnh) mà không phải tải về; vẫn có nút Tải xuống.
export function DocumentPreviewDialog({ manager, url, type, fileName, onClose }: DocumentPreviewDialogProps) {
  const state = useDocumentObjectUrl(manager, url, type);
  return (
    <Dialog open onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="flex h-[90dvh] flex-col sm:max-w-5xl">
        <DialogHeader className="pr-8">
          <DialogTitle className="truncate">{fileName}</DialogTitle>
        </DialogHeader>
        <PreviewBody state={state} type={type} fileName={fileName} />
        <DialogFooter>
          {/* Tải từ blob đã có (không gọi API lần nữa); chưa tải xong / lỗi thì chưa có gì để lưu. */}
          {state.status === "ready" ? (
            <a href={state.url} download={fileName} className={buttonVariants({ variant: "outline" })}>
              <Download />
              Tải xuống
            </a>
          ) : (
            <span className={buttonVariants({ variant: "outline" })} aria-disabled="true">
              <Download />
              Tải xuống
            </span>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
