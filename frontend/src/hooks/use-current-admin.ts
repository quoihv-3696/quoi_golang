"use client";

import { useQuery } from "@tanstack/react-query";

import { fetchCurrentAdmin } from "@/lib/current-admin";

export const CURRENT_ADMIN_QUERY_KEY = ["admin", "me"] as const;

export function useCurrentAdmin() {
  return useQuery({
    queryKey: CURRENT_ADMIN_QUERY_KEY,
    queryFn: fetchCurrentAdmin,
    retry: false,
    staleTime: 5 * 60_000,
  });
}
