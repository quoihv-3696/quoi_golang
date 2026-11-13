"use client";

import { RotateCw, Scan, ZoomIn, ZoomOut } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";

const ZOOM_STEPS = [1, 1.5, 2, 3, 4];

type Size = { w: number; h: number };

// Xem ảnh: mặc định vừa khung (ảnh nhỏ giữ nguyên cỡ), phóng to theo bậc và xoay 90° — chỉ để xem, không đổi tệp gốc.
// Khối bọc có đúng kích thước của ảnh sau khi xoay / phóng nên khung cuộn được khi ảnh lớn hơn khung; ảnh nằm giữa khối
// bọc và xoay bằng transform.
export function ImageViewer({ src, alt }: { src: string; alt: string }) {
  const frameRef = useRef<HTMLDivElement>(null);
  const [frame, setFrame] = useState<Size>({ w: 0, h: 0 });
  const [natural, setNatural] = useState<Size>({ w: 0, h: 0 });
  const [zoomIndex, setZoomIndex] = useState(0);
  const [rotation, setRotation] = useState(0);

  useEffect(() => {
    const el = frameRef.current;
    if (!el) return;
    const observer = new ResizeObserver(([entry]) =>
      setFrame({ w: entry.contentRect.width, h: entry.contentRect.height }),
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  const sideways = rotation % 180 !== 0;
  const box = sideways ? { w: natural.h, h: natural.w } : natural;
  const loaded = box.w > 0 && box.h > 0 && frame.w > 0 && frame.h > 0;
  const fit = loaded ? Math.min(frame.w / box.w, frame.h / box.h, 1) : 0;
  const scale = fit * ZOOM_STEPS[zoomIndex];

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-2">
      <div className="flex flex-wrap items-center gap-1">
        <Button
          variant="outline"
          size="icon-sm"
          aria-label="Thu nhỏ"
          disabled={zoomIndex === 0}
          onClick={() => setZoomIndex((i) => i - 1)}
        >
          <ZoomOut />
        </Button>
        <span className="text-muted-foreground w-12 text-center text-xs tabular-nums">
          {Math.round(ZOOM_STEPS[zoomIndex] * 100)}%
        </span>
        <Button
          variant="outline"
          size="icon-sm"
          aria-label="Phóng to"
          disabled={zoomIndex === ZOOM_STEPS.length - 1}
          onClick={() => setZoomIndex((i) => i + 1)}
        >
          <ZoomIn />
        </Button>
        <Button variant="outline" size="sm" disabled={zoomIndex === 0} onClick={() => setZoomIndex(0)}>
          <Scan />
          Vừa khung
        </Button>
        <Button variant="outline" size="sm" onClick={() => setRotation((r) => (r + 90) % 360)}>
          <RotateCw />
          Xoay
        </Button>
      </div>
      <div ref={frameRef} className="bg-muted/40 flex min-h-0 flex-1 overflow-auto rounded-md">
        <div className="relative m-auto shrink-0" style={{ width: box.w * scale, height: box.h * scale }}>
          {/* Ảnh là blob: URL tạm trong bộ nhớ, next/image không tối ưu được. */}
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={src}
            alt={alt}
            onLoad={(e) => setNatural({ w: e.currentTarget.naturalWidth, h: e.currentTarget.naturalHeight })}
            className={loaded ? "absolute top-1/2 left-1/2 max-w-none" : "invisible absolute"}
            style={
              loaded
                ? {
                    width: natural.w * scale,
                    height: natural.h * scale,
                    transform: `translate(-50%, -50%) rotate(${rotation}deg)`,
                  }
                : undefined
            }
          />
        </div>
      </div>
    </div>
  );
}
