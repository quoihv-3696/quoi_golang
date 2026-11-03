"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";

import { type CurrentCitizen, fetchCurrentCitizen } from "@/lib/citizen-auth";
import { CITIZEN_APPLICATIONS_QUERY_PREFIX } from "@/lib/citizen-applications";
import { CITIZEN_NOTIFICATIONS_QUERY_PREFIX } from "@/lib/citizen-notifications";
import { CITIZEN_PROFILE_QUERY_PREFIX } from "@/lib/citizen-profile";
import { subscribeCitizenSession } from "@/lib/citizen-session";

export const CURRENT_CITIZEN_QUERY_KEY = ["citizen", "me"] as const;

// useCurrentCitizen lấy công dân đang đăng nhập bằng cookie phiên (GET /api/me; 401 = khách, không báo lỗi).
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

  useEffect(
    () =>
      subscribeCitizenSession((event) => {
        if (event === "signed-out") {
          queryClient.setQueryData<CurrentCitizen | null>(CURRENT_CITIZEN_QUERY_KEY, null);
          // Không để hồ sơ cá nhân của người vừa đăng xuất nằm lại trong bộ nhớ tab.
          queryClient.removeQueries({ queryKey: CITIZEN_PROFILE_QUERY_PREFIX });
          queryClient.removeQueries({ queryKey: CITIZEN_NOTIFICATIONS_QUERY_PREFIX });
          queryClient.removeQueries({ queryKey: CITIZEN_APPLICATIONS_QUERY_PREFIX });
        }
        // "locked" do AccountLockedWatcher xử lý (đăng xuất rồi phát "signed-out"); tải lại /me lúc này chỉ lặp lại 403.
        else if (event === "signed-in") void queryClient.invalidateQueries({ queryKey: CURRENT_CITIZEN_QUERY_KEY });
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
