import {
  HouseIcon,
  MegaphoneIcon,
  CalendarDaysIcon,
  LinkIcon,
  SettingsIcon,
  ShieldIcon,
  type LucideIcon,
} from "lucide-react";

export type NavItem = {
  title: string;
  /** 不含 basePath 的路徑，例如 "/ads/?type=boot"。 */
  href?: string;
  icon?: LucideIcon;
  children?: NavItem[];
};

// 暫時寫死的選單。階段 2 改為依 GET /admin/api/auth/me 回傳的 admin_menu 與角色產生。
export const NAV: NavItem[] = [
  { title: "首頁", href: "/", icon: HouseIcon },
  {
    title: "廣告",
    icon: MegaphoneIcon,
    children: [
      { title: "大廳廣告", href: "/ads/?type=boot" },
      { title: "節目廣告", href: "/ads/?type=program" },
      { title: "節目上方廣告", href: "/ads/?type=program_top" },
    ],
  },
  { title: "節目週曆", href: "/programs/", icon: CalendarDaysIcon },
  { title: "站台連結", href: "/link/", icon: LinkIcon },
  { title: "設定", href: "/setting/", icon: SettingsIcon },
  {
    title: "系統管理",
    icon: ShieldIcon,
    children: [
      { title: "管理員", href: "/auth/users/" },
      { title: "角色", href: "/auth/roles/" },
      { title: "權限", href: "/auth/permissions/" },
      { title: "選單", href: "/auth/menu/" },
      { title: "操作紀錄", href: "/auth/logs/" },
    ],
  },
];
