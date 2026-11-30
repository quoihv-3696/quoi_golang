"use client";

import { createContext, useEffect, useMemo, useState } from "react";

import { useAdminRealtimeSync } from "@/hooks/use-admin-realtime-sync";
import { useCitizenRealtimeSync } from "@/hooks/use-citizen-realtime-sync";
import { useCurrentCitizen } from "@/hooks/use-current-citizen";
import { adminTokens } from "@/lib/api-client";
import { citizenTokens } from "@/lib/citizen-session";
import { createRealtimeClient } from "@/lib/realtime-client";
import { createRealtimeBus } from "@/lib/realtime-event-bus";

type Subscribe = ReturnType<typeof createRealtimeBus>["subscribe"];
// Mặc định (ngoài provider): không có sự kiện nào, subscribe trả hàm hủy rỗng.
export const RealtimeContext = createContext<{ subscribe: Subscribe }>({ subscribe: () => () => undefined });

// Giá trị ghi vào bản build lúc build (NEXT_PUBLIC_*), phải tham chiếu trực tiếp process.env.NEXT_PUBLIC_WS_URL.
// Rỗng hoặc không phải ws:// / wss:// thì tắt realtime, phần còn lại của ứng dụng không đổi.
function realtimeUrl(): string | null {
  const url = (process.env.NEXT_PUBLIC_WS_URL ?? "").trim();
  return /^wss?:\/\//.test(url) ? url : null;
}

function RealtimeProvider({
  audience,
  enabled,
  children,
}: {
  audience: "citizen" | "admin";
  enabled: boolean;
  children: React.ReactNode;
}) {
  // Bus giữ nguyên suốt đời provider: client tạo / hủy theo đăng nhập mà người nghe không phải đăng ký lại.
  const [bus] = useState(createRealtimeBus);
  // Chỉ chia sẻ subscribe (ổn định): người dùng context không thể emit sự kiện giả vào bus.
  const value = useMemo(() => ({ subscribe: bus.subscribe }), [bus]);
  const url = realtimeUrl();

  useEffect(() => {
    if (!enabled || !url) return;
    const client = createRealtimeClient({
      url,
      bus,
      tokens: audience === "admin" ? adminTokens : citizenTokens,
    });
    client.start();
    return () => client.stop();
  }, [audience, enabled, url, bus]);

  return <RealtimeContext.Provider value={value}>{children}</RealtimeContext.Provider>;
}

function CitizenRealtimeSync() {
  useCitizenRealtimeSync();
  return null;
}

function AdminRealtimeSync() {
  useAdminRealtimeSync();
  return null;
}

// Công dân: layout công khai nên chỉ kết nối khi đã đăng nhập (đăng xuất thì client dừng).
export function CitizenRealtimeProvider({ children }: { children: React.ReactNode }) {
  const { citizen } = useCurrentCitizen();
  return (
    <RealtimeProvider audience="citizen" enabled={citizen !== undefined}>
      <CitizenRealtimeSync />
      {children}
    </RealtimeProvider>
  );
}

// Quản trị: chỉ gắn sau khi DashboardShell đã có tài khoản admin, nên luôn kết nối.
export function AdminRealtimeProvider({ children }: { children: React.ReactNode }) {
  return (
    <RealtimeProvider audience="admin" enabled>
      <AdminRealtimeSync />
      {children}
    </RealtimeProvider>
  );
}
