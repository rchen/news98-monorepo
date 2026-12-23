"use client";

import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import {
  Sidebar,
  SidebarContent,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  SidebarRail,
} from "@/components/ui/sidebar";
import { useMemo } from "react";
import { useAuth } from "@/lib/auth";
import { buildNav, type NavItem } from "@/lib/nav";

/** 判斷選單項目是否對應目前頁面：路徑相同，且 href 裡的 query 參數都相符。 */
function useIsActive() {
  const pathname = usePathname();
  const searchParams = useSearchParams();
  return (href?: string) => {
    if (!href) return false;
    const url = new URL(href, "http://x");
    const norm = (p: string) => (p.endsWith("/") ? p : p + "/");
    if (norm(url.pathname) !== norm(pathname)) return false;
    for (const [k, v] of url.searchParams) {
      if (searchParams.get(k) !== v) return false;
    }
    return true;
  };
}

/** 子項目的連結：站內用 next/link，外部網址開新分頁。 */
function itemLink(item: NavItem) {
  if (item.external) return <a href={item.external} target="_blank" rel="noreferrer" />;
  return <Link href={item.href ?? "/"} />;
}

export function AppSidebar() {
  const isActive = useIsActive();
  const { me } = useAuth();
  const nav = useMemo(() => buildNav(me.menu), [me.menu]);

  const renderItem = (item: NavItem) => {
    const Icon = item.icon;
    if (item.children.length > 0) {
      return (
        <SidebarMenuItem key={item.key}>
          <SidebarMenuButton tooltip={item.title}>
            <Icon />
            <span>{item.title}</span>
          </SidebarMenuButton>
          <SidebarMenuSub>
            {item.children.map((child) => (
              <SidebarMenuSubItem key={child.key}>
                <SidebarMenuSubButton isActive={isActive(child.href)} render={itemLink(child)}>
                  <span>{child.title}</span>
                </SidebarMenuSubButton>
              </SidebarMenuSubItem>
            ))}
          </SidebarMenuSub>
        </SidebarMenuItem>
      );
    }
    return (
      <SidebarMenuItem key={item.key}>
        <SidebarMenuButton tooltip={item.title} isActive={isActive(item.href)} render={itemLink(item)}>
          <Icon />
          <span>{item.title}</span>
        </SidebarMenuButton>
      </SidebarMenuItem>
    );
  };

  return (
    <Sidebar collapsible="icon">
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton size="lg" render={<Link href="/" />}>
              <div className="bg-primary text-primary-foreground flex size-8 items-center justify-center rounded-md text-sm font-bold">
                98
              </div>
              <span className="font-semibold">News98 CRM</span>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupContent>
            <SidebarMenu>{nav.map(renderItem)}</SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>
      <SidebarRail />
    </Sidebar>
  );
}
