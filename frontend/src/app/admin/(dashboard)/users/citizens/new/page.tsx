import { CitizenForm } from "@/components/users/citizen-form";
import { UserBreadcrumb } from "@/components/users/user-breadcrumb";

export default function NewCitizenAccountPage() {
  return (
    <div className="flex flex-col gap-6">
      <UserBreadcrumb kind="citizen" current="Thêm công dân" />
      <CitizenForm />
    </div>
  );
}
