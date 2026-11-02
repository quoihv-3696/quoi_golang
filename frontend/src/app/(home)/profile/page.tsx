import type { Metadata } from "next";

import { ProfileView } from "@/components/citizen/profile-view";

export const metadata: Metadata = { title: "Hồ sơ cá nhân" };

export default function CitizenProfilePage() {
  return <ProfileView />;
}
