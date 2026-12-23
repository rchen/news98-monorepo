import { HealthStatus } from "@/components/health-status";
import { PageHeader } from "@/components/page-header";

// 暫時的首頁。階段 4 改為顯示 News98.md（規格 §7.1）。
export default function Home() {
  return (
    <>
      <PageHeader title="首頁" description="Go 後台開發中，功能依 doc/roadmap.md 逐步完成。" />
      <HealthStatus />
    </>
  );
}
