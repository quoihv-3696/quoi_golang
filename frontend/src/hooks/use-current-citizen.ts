"use client";

import { type QueryClient, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef } from "react";

import { type CurrentCitizen, fetchCurrentCitizen } from "@/lib/citizen-auth";
import { CITIZEN_APPLICATIONS_QUERY_PREFIX } from "@/lib/citizen-applications";
import { CITIZEN_NOTIFICATIONS_QUERY_PREFIX } from "@/lib/citizen-notifications";
import { CITIZEN_PROFILE_QUERY_PREFIX } from "@/lib/citizen-profile";
import { isDeliberateSignOut, subscribeCitizenSession } from "@/lib/citizen-session";

export const CURRENT_CITIZEN_QUERY_KEY = ["citizen", "me"] as const;

// clearCitizenData xóa khỏi bộ nhớ tab mọi dữ liệu cá nhân của công dân (hồ sơ cá nhân, thông báo, hồ sơ dịch vụ).
function clearCitizenData(queryClient: QueryClient) {
  queryClient.removeQueries({ queryKey: CITIZEN_PROFILE_QUERY_PREFIX });
  queryClient.removeQueries({ queryKey: CITIZEN_NOTIFICATIONS_QUERY_PREFIX });
  queryClient.removeQueries({ queryKey: CITIZEN_APPLICATIONS_QUERY_PREFIX });
}

// useCurrentCitizen lấy công dân đang đăng nhập (GET /api/me bằng Bearer; middleware tự refresh khi cần; 401 = khách,
// không báo lỗi).
// Đăng nhập / đăng xuất / 401 ở bất kỳ đâu trong tab này cập nhật ngay qua citizenSession; tab khác (hoặc phiên bị thu
// hồi ở nơi khác) hỏi lại /api/me mỗi khi tab lấy lại focus, không chờ hết staleTime.
export function useCurrentCitizen() {
  const queryClient = useQueryClient();
  const query = useQuery({
    queryKey: CURRENT_CITIZEN_QUERY_KEY,
    queryFn: fetchCurrentCitizen,
    retry: false,
    staleTime: 5 * 60_000,
    refetchOnWindowFocus: "always",
  });

  // "locked" do AccountLockedWatcher xử lý (đăng xuất rồi phát "signed-out"): nhớ để lần "signed-out" ngay sau đó được
  // coi là đăng xuất thật.
  const locked = useRef(false);
  // id công dân cuối cùng đã biết (giữ nguyên khi phiên hết hạn) để nhận ra đăng nhập sang tài khoản khác.
  const lastCitizenId = useRef<number | undefined>(undefined);
  const currentId = query.data?.id;
  useEffect(() => {
    if (currentId !== undefined) lastCitizenId.current = currentId;
  }, [currentId]);
  useEffect(
    () =>
      subscribeCitizenSession((event) => {
        if (event === "locked") locked.current = true;
        else if (event === "signed-out") {
          queryClient.setQueryData<CurrentCitizen | null>(CURRENT_CITIZEN_QUERY_KEY, null);
          // Đăng xuất chủ động hoặc bị khóa: không để dữ liệu cá nhân của người vừa đăng xuất nằm lại trong bộ nhớ tab
          // (máy dùng chung). Hết phiên (401 ngoài ý muốn) thì giữ nguyên: trang đang mở hiện tiếp dưới hộp thoại đăng
          // nhập lại, các query tạm dừng tới khi đăng nhập xong (hooks/use-session-expired).
          if (isDeliberateSignOut() || locked.current) {
            clearCitizenData(queryClient);
          }
        } else if (event === "signed-in") {
          locked.current = false;
          // Tải lại /me và đánh dấu cũ mọi dữ liệu công dân: query đang tạm dừng sẽ tải mới khi được bật lại, form giữ nguyên.
          const previousId = lastCitizenId.current;
          void queryClient.invalidateQueries({ queryKey: ["citizen"] }).then(() => {
            // Đăng nhập sang tài khoản khác (vd. "Đăng nhập tài khoản khác" sau khi hết phiên): dữ liệu người trước không
            // được nằm lại trong bộ nhớ, như đăng xuất chủ động. Cùng người đăng nhập lại thì giữ nguyên.
            const nextId = queryClient.getQueryData<CurrentCitizen | null>(CURRENT_CITIZEN_QUERY_KEY)?.id;
            if (previousId !== undefined && nextId !== undefined && nextId !== previousId)
              clearCitizenData(queryClient);
          });
        }
      }),
    [queryClient],
  );

  const citizen = query.data ?? undefined;
  return {
    // Lỗi tạm (mạng / 5xx) khi chưa có dữ liệu vẫn coi là đang đăng nhập chưa rõ, để header hiện nút thử lại thay vì "khách".
    signedIn: citizen !== undefined || query.isError,
    citizen,
    isLoading: query.isLoading,
    error: query.error,
    refetch: query.refetch,
  };
}
