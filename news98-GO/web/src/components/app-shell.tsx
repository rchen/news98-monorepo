"use client";

import { Suspense } from "react";
import { AppSidebar } from "@/components/app-sidebar";
import { ConfirmProvider } from "@/components/confirm-dialog";
import { Separator } from "@/components/ui/separator";
import { SidebarInset, SidebarProvider, SidebarTrigger } from "@/components/ui/sidebar";

/** 後台版面：左側選單 + 頂部列 + 內容。登入頁以外的頁面都使用。 */
export function AppShell({ children }: { children: React.ReactNode }) {
  return (
    <ConfirmProvider>
      <SidebarProvider>
        {/* 選單讀取 query string 判斷目前頁面，靜態匯出時需要 Suspense。 */}
        <Suspense>
          <AppSidebar />
        </Suspense>
        <SidebarInset>
          <header className="flex h-14 shrink-0 items-center gap-2 border-b px-4">
            <SidebarTrigger className="-ml-1" />
            <Separator orientation="vertical" className="mr-2 h-4" />
            <span className="text-muted-foreground text-sm">九八新聞台後台</span>
            {/* 階段 2：右側放目前使用者與登出 */}
          </header>
          <div className="flex flex-1 flex-col gap-6 p-6">{children}</div>
        </SidebarInset>
      </SidebarProvider>
    </ConfirmProvider>
  );
}
