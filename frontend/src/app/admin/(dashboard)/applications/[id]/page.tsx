"use client";

import { useParams } from "next/navigation";

import { AdminApplicationDetailView } from "@/components/applications/application-detail-view";

export default function AdminApplicationDetailPage() {
  return <AdminApplicationDetailView id={Number(useParams<{ id: string }>().id)} />;
}
