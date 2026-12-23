import { PageHeader } from "@/components/page-header";
import { PermissionForm } from "../permission-form";

export default function NewPermissionPage() {
  return (
    <>
      <PageHeader title="新增權限" />
      <PermissionForm />
    </>
  );
}
