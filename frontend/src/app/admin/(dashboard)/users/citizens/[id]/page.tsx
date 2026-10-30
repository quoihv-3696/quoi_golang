"use client";

import { useParams } from "next/navigation";

import { CitizenDetail } from "@/components/users/citizen-detail";

export default function CitizenAccountDetailPage() {
  return <CitizenDetail id={Number(useParams<{ id: string }>().id)} />;
}
