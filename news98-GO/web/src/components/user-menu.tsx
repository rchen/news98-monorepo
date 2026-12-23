"use client";

import Link from "next/link";
import { LogOutIcon, UserCogIcon } from "lucide-react";
import { toast } from "sonner";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { errorMessage } from "@/lib/api";
import { useAuth } from "@/lib/auth";

/** 頂部列右側：目前使用者、個人設定、登出。 */
export function UserMenu() {
  const { me, logout } = useAuth();
  const { user } = me;

  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="ghost" className="gap-2 px-2" />}>
        <Avatar className="size-6">
          {user.avatar && <AvatarImage src={user.avatar} alt="" />}
          <AvatarFallback className="text-xs">{user.name.slice(0, 1)}</AvatarFallback>
        </Avatar>
        <span className="text-sm">{user.name}</span>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-48">
        <DropdownMenuGroup>
          <DropdownMenuLabel>
            <div className="text-foreground font-medium">{user.name}</div>
            <div className="text-muted-foreground text-xs font-normal">
              {user.username}
              {me.roles.length > 0 && ` · ${me.roles.map((r) => r.name).join("、")}`}
            </div>
          </DropdownMenuLabel>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuItem render={<Link href="/auth/setting/" />}>
          <UserCogIcon />
          個人設定
        </DropdownMenuItem>
        <DropdownMenuItem
          onClick={() => logout().catch((e) => toast.error(`登出失敗：${errorMessage(e)}`))}
        >
          <LogOutIcon />
          登出
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
