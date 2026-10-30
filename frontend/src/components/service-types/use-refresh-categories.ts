"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { SERVICE_CATEGORIES_QUERY_KEY } from "@/lib/service-categories";
import { SERVICE_TYPES_QUERY_KEY } from "@/lib/service-types";

// Nhóm đổi thì tên / số dịch vụ trong danh sách dịch vụ cũng đổi nên làm mới cả hai.
export function useRefreshCategories() {
  const queryClient = useQueryClient();
  return useCallback(async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: SERVICE_CATEGORIES_QUERY_KEY }),
      queryClient.invalidateQueries({ queryKey: SERVICE_TYPES_QUERY_KEY }),
    ]);
  }, [queryClient]);
}
