import { Suspense } from "react";
import { LoginForm } from "./login-form";

export const metadata = { title: "登入 - News98 CRM" };

export default function LoginPage() {
  return (
    <main className="bg-muted/40 flex min-h-screen items-center justify-center p-6">
      {/* LoginForm 讀取 ?next=，靜態匯出時需要 Suspense。 */}
      <Suspense>
        <LoginForm />
      </Suspense>
    </main>
  );
}
