import {
  BanIcon,
  BarChart3Icon,
  BellIcon,
  CalendarDaysIcon,
  CircleIcon,
  FileTextIcon,
  HistoryIcon,
  HouseIcon,
  ImageIcon,
  LinkIcon,
  ListIcon,
  ListTodoIcon,
  MegaphoneIcon,
  MenuIcon,
  MicIcon,
  RadioIcon,
  SettingsIcon,
  ShieldIcon,
  SmartphoneIcon,
  TagIcon,
  UserIcon,
  UsersIcon,
  VideoIcon,
  type LucideIcon,
} from "lucide-react";
import type { MenuItem } from "@/lib/auth";

export type NavItem = {
  key: string;
  title: string;
  /** 站內頁面：不含 basePath 的路徑，例如 "/ads/?type=boot"，交給 next/link。 */
  href?: string;
  /** 外部網址：用 <a target="_blank"> 開啟。 */
  external?: string;
  icon: LucideIcon;
  children: NavItem[];
};

// admin_menu.icon 存的是 Font Awesome 4 的名稱（laravel-admin 的選單管理頁選的），
// 這裡對應到 lucide；沒有對應的用圓點。
const ICONS: Record<string, LucideIcon> = {
  "fa-bar-chart": BarChart3Icon,
  "fa-dashboard": HouseIcon,
  "fa-home": HouseIcon,
  "fa-adn": MegaphoneIcon,
  "fa-bullhorn": MegaphoneIcon,
  "fa-image": ImageIcon,
  "fa-picture-o": ImageIcon,
  "fa-calendar": CalendarDaysIcon,
  "fa-link": LinkIcon,
  "fa-cog": SettingsIcon,
  "fa-cogs": SettingsIcon,
  "fa-gear": SettingsIcon,
  "fa-tasks": ShieldIcon,
  "fa-users": UsersIcon,
  "fa-user": UserIcon,
  "fa-ban": BanIcon,
  "fa-bars": MenuIcon,
  "fa-history": HistoryIcon,
  "fa-list": ListIcon,
  "fa-list-ul": ListIcon,
  "fa-list-alt": ListTodoIcon,
  "fa-file": FileTextIcon,
  "fa-file-text": FileTextIcon,
  "fa-bell": BellIcon,
  "fa-mobile": SmartphoneIcon,
  "fa-microphone": MicIcon,
  "fa-podcast": RadioIcon,
  "fa-video-camera": VideoIcon,
  "fa-tag": TagIcon,
  "fa-tags": TagIcon,
};

/** 選單管理頁的圖示選項：每個 lucide 圖示取第一個對應的 Font Awesome 名稱。 */
export const MENU_ICONS: { name: string; icon: LucideIcon }[] = Object.entries(ICONS)
  .filter(([, icon], i, all) => all.findIndex(([, x]) => x === icon) === i)
  .map(([name, icon]) => ({ name, icon }));

/** Font Awesome 名稱（可能帶 "fa " 前綴或多個 class）對應到 lucide 圖示。 */
export function menuIcon(fa: string): LucideIcon {
  for (const cls of fa.split(/\s+/)) {
    const icon = ICONS[cls];
    if (icon) return icon;
  }
  return CircleIcon;
}

/**
 * admin_menu.uri 轉成前端連結。laravel-admin 的 uri 相對於 /admin：
 *   ""                → 群組，沒有連結
 *   "/"               → "/"
 *   "ads?type=boot"   → "/ads/?type=boot"（trailingSlash）
 *   "http(s)://..."   → 外部網址
 */
export function menuLink(uri: string): Pick<NavItem, "href" | "external"> {
  const u = uri.trim();
  if (u === "") return {};
  if (/^https?:\/\//i.test(u)) return { external: u };
  const [rawPath, ...rest] = u.split("?");
  const query = rest.join("?");
  let path = "/" + rawPath.replace(/^\/+/, "").replace(/^admin(\/|$)/, "");
  if (!path.endsWith("/")) path += "/";
  return { href: query ? `${path}?${query}` : path };
}

/**
 * me.menu 轉成側邊選單。側邊選單只有兩層，更深的項目攤平到第二層。
 */
export function buildNav(menu: MenuItem[]): NavItem[] {
  const flatten = (items: MenuItem[]): MenuItem[] =>
    items.flatMap((m) => (m.uri.trim() === "" ? flatten(m.children) : [m, ...flatten(m.children)]));
  return menu.map((m) => ({
    key: String(m.id),
    title: m.title,
    icon: menuIcon(m.icon),
    ...menuLink(m.uri),
    children: flatten(m.children).map((c) => ({
      key: String(c.id),
      title: c.title,
      icon: menuIcon(c.icon),
      ...menuLink(c.uri),
      children: [],
    })),
  }));
}
