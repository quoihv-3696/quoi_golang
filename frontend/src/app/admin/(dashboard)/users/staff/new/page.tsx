import { StaffForm } from "@/components/users/staff-form";
import { UserBreadcrumb } from "@/components/users/user-breadcrumb";

export default function NewStaffAccountPage() {
  return (
    <div className="flex flex-col gap-6">
      <UserBreadcrumb kind="staff" current="Thêm cán bộ" />
      <StaffForm />
    </div>
  );
}
