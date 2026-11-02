"use client";

import { useParams } from "next/navigation";

import { StaffDetail } from "@/components/users/staff-detail";

export default function StaffAccountDetailPage() {
  return <StaffDetail id={Number(useParams<{ id: string }>().id)} />;
}
