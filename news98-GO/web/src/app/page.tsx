import { HealthStatus } from "@/components/health-status";

// 暫時的首頁：確認前端已打包進 Go 執行檔，且能呼叫 Go API。
// 正式頁面依 ../doc/roadmap.md 逐步實作。
export default function Home() {
  return (
    <main className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-6 px-6 py-16">
      <h1 className="text-2xl font-semibold">News98 CRM</h1>
      <p className="text-muted-foreground">
        Go 後台骨架。前端由 Next.js 靜態匯出，打包進 Go 執行檔。
      </p>
      <HealthStatus />
    </main>
  );
}
