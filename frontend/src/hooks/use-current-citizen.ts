"use client";

import { useQuery } from "@tanstack/react-query";
import { useSyncExternalStore } from "react";

import { fetchCurrentCitizen } from "@/lib/citizen-auth";
import { citizenSessionId, getCitizenToken, subscribeCitizenToken } from "@/lib/citizen-session";

export const CURRENT_CITIZEN_QUERY_KEY = ["citizen", "me"] as const;

// useCitizenToken đọc token công dân; phía server luôn là null nên lần hydrate đầu khớp HTML, sau đó mới đọc localStorage.
export function useCitizenToken(): string | null {
  return useSyncExternalStore(subscribeCitizenToken, getCitizenToken, () => null);
}

// useCurrentCitizen lấy công dân đang đăng nhập (GET /api/me) khi có token. Token hết hiệu lực thì citizenApi xóa token
// nên hook tự về trạng thái khách.
export function useCurrentCitizen() {
  const token = useCitizenToken();
  const query = useQuery({
    queryKey: [...CURRENT_CITIZEN_QUERY_KEY, token ? citizenSessionId(token) : null],
    queryFn: fetchCurrentCitizen,
    enabled: token !== null,
    retry: false,
    staleTime: 5 * 60_000,
  });
  return {
    signedIn: token !== null,
    citizen: token ? query.data : undefined,
    isLoading: token !== null && query.isLoading,
    error: token ? query.error : null,
    refetch: query.refetch,
  };
}
