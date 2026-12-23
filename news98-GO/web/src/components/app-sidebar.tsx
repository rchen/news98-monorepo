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
import { NAV, type NavItem } from "@/lib/nav";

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

export function AppSidebar() {
  const isActive = useIsActive();

  const renderItem = (item: NavItem) => {
    const Icon = item.icon;
    if (item.children) {
      return (
        <SidebarMenuItem key={item.title}>
          <SidebarMenuButton tooltip={item.title}>
            {Icon && <Icon />}
            <span>{item.title}</span>
          </SidebarMenuButton>
          <SidebarMenuSub>
            {item.children.map((child) => (
              <SidebarMenuSubItem key={child.title}>
                <SidebarMenuSubButton
                  isActive={isActive(child.href)}
                  render={<Link href={child.href ?? "/"} />}
                >
                  <span>{child.title}</span>
                </SidebarMenuSubButton>
              </SidebarMenuSubItem>
            ))}
          </SidebarMenuSub>
        </SidebarMenuItem>
      );
    }
    return (
      <SidebarMenuItem key={item.title}>
        <SidebarMenuButton
          tooltip={item.title}
          isActive={isActive(item.href)}
          render={<Link href={item.href ?? "/"} />}
        >
          {Icon && <Icon />}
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
            <SidebarMenu>{NAV.map(renderItem)}</SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>
      <SidebarRail />
    </Sidebar>
  );
}
