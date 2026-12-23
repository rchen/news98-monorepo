"use client";

import { useState } from "react";
import Link from "next/link";
import {
  ArrowDownIcon,
  ArrowUpIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  ExternalLinkIcon,
  GripVerticalIcon,
  MoreHorizontalIcon,
  PencilIcon,
  Trash2Icon,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import type { CheckboxOption } from "@/components/checkbox-group";
import { MenuIcon } from "@/components/menu-icon";
import { cn } from "@/lib/utils";
import { moveNode, shiftNode, type DropPosition } from "./tree";
import type { MenuNode } from "./types";

/**
 * 選單樹：拖曳排序（拖到項目的上緣 / 下緣放在前後，中間放進底下），或用每列的「⋯」選單移動。
 * 變更只在本地，按「儲存排序」才送出（同 laravel-admin）。
 */
export function MenuTree({
  tree,
  roles,
  onChange,
  onDelete,
}: {
  tree: MenuNode[];
  roles: CheckboxOption[];
  onChange: (tree: MenuNode[]) => void;
  onDelete: (node: MenuNode) => void;
}) {
  const [dragId, setDragId] = useState<number | null>(null);
  const [drop, setDrop] = useState<{ id: number; pos: DropPosition } | null>(null);
  const roleName = (id: number) => roles.find((r) => r.id === id)?.name ?? `#${id}`;

  const position = (e: React.DragEvent<HTMLElement>): DropPosition => {
    const rect = e.currentTarget.getBoundingClientRect();
    const y = (e.clientY - rect.top) / rect.height;
    return y < 0.25 ? "before" : y > 0.75 ? "after" : "inside";
  };

  const shift = (id: number, op: Parameters<typeof shiftNode>[2]) => {
    const next = shiftNode(tree, id, op);
    if (next) onChange(next);
  };

  const renderNode = (node: MenuNode, depth: number, index: number, siblings: MenuNode[]) => {
    const target = drop?.id === node.id ? drop.pos : null;
    const external = /^https?:\/\//i.test(node.uri);
    return (
      <li key={node.id}>
        <div
          draggable
          onDragStart={(e) => {
            e.dataTransfer.effectAllowed = "move";
            e.dataTransfer.setData("text/plain", String(node.id));
            setDragId(node.id);
          }}
          onDragEnd={() => {
            setDragId(null);
            setDrop(null);
          }}
          onDragOver={(e) => {
            if (dragId === null || dragId === node.id) return;
            e.preventDefault();
            const pos = position(e);
            if (drop?.id !== node.id || drop.pos !== pos) setDrop({ id: node.id, pos });
          }}
          onDragLeave={() => setDrop((d) => (d?.id === node.id ? null : d))}
          onDrop={(e) => {
            e.preventDefault();
            if (dragId !== null && dragId !== node.id) {
              const next = moveNode(tree, dragId, node.id, position(e));
              if (next) onChange(next);
            }
            setDragId(null);
            setDrop(null);
          }}
          className={cn(
            "group hover:bg-muted/60 relative flex items-center gap-2 rounded-md border border-transparent py-1.5 pr-1",
            dragId === node.id && "opacity-40",
            target === "inside" && "border-primary bg-primary/5",
          )}
          style={{ paddingLeft: depth * 24 + 4 }}
        >
          {target === "before" && <div className="bg-primary absolute inset-x-0 -top-px h-0.5" />}
          {target === "after" && <div className="bg-primary absolute inset-x-0 -bottom-px h-0.5" />}
          <GripVerticalIcon className="text-muted-foreground size-4 shrink-0 cursor-grab" aria-hidden />
          <MenuIcon name={node.icon} className="size-4 shrink-0" aria-hidden />
          <span className="font-medium">{node.title}</span>
          {node.uri && (
            <span className="text-muted-foreground inline-flex min-w-0 items-center gap-1 truncate text-xs">
              {external && <ExternalLinkIcon className="size-3" />}
              {node.uri}
            </span>
          )}
          <span className="flex flex-wrap gap-1">
            {node.roles.map((id) => (
              <Badge key={id} variant="secondary">
                {roleName(id)}
              </Badge>
            ))}
          </span>
          <span className="ml-auto flex shrink-0 items-center">
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={`編輯 ${node.title}`}
              nativeButton={false}
              render={<Link href={`/auth/menu/edit/?id=${node.id}`} />}
            >
              <PencilIcon />
            </Button>
            <DropdownMenu>
              <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={`移動 ${node.title}`} />}>
                <MoreHorizontalIcon />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem disabled={index === 0} onClick={() => shift(node.id, "up")}>
                  <ArrowUpIcon />
                  上移
                </DropdownMenuItem>
                <DropdownMenuItem disabled={index === siblings.length - 1} onClick={() => shift(node.id, "down")}>
                  <ArrowDownIcon />
                  下移
                </DropdownMenuItem>
                <DropdownMenuItem disabled={depth === 0} onClick={() => shift(node.id, "outdent")}>
                  <ChevronLeftIcon />
                  移到上一層
                </DropdownMenuItem>
                <DropdownMenuItem disabled={index === 0} onClick={() => shift(node.id, "indent")}>
                  <ChevronRightIcon />
                  移到「{index > 0 ? siblings[index - 1].title : ""}」底下
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem variant="destructive" onClick={() => onDelete(node)}>
                  <Trash2Icon />
                  刪除
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </span>
        </div>
        {node.children.length > 0 && (
          <ul>{node.children.map((c, i) => renderNode(c, depth + 1, i, node.children))}</ul>
        )}
      </li>
    );
  };

  if (tree.length === 0) return <p className="text-muted-foreground py-8 text-center text-sm">沒有選單</p>;
  return <ul className="space-y-0.5">{tree.map((n, i) => renderNode(n, 0, i, tree))}</ul>;
}
