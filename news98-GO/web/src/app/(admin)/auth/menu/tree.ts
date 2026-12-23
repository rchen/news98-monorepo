import type { MenuNode } from "./types";

export type DropPosition = "before" | "after" | "inside";

/** 找出節點所在的陣列與位置。 */
function locate(tree: MenuNode[], id: number): { list: MenuNode[]; index: number; parent: MenuNode | null } | null {
  const walk = (list: MenuNode[], parent: MenuNode | null): ReturnType<typeof locate> => {
    for (let i = 0; i < list.length; i++) {
      if (list[i].id === id) return { list, index: i, parent };
      const found = walk(list[i].children, list[i]);
      if (found) return found;
    }
    return null;
  };
  return walk(tree, null);
}

const clone = (tree: MenuNode[]): MenuNode[] => tree.map((n) => ({ ...n, children: clone(n.children) }));

/** ancestor 是否為 id 本身或其上層。 */
export function isWithin(tree: MenuNode[], ancestor: number, id: number): boolean {
  const node = find(tree, ancestor);
  if (!node) return false;
  const walk = (n: MenuNode): boolean => n.id === id || n.children.some(walk);
  return walk(node);
}

export function find(tree: MenuNode[], id: number): MenuNode | null {
  const loc = locate(tree, id);
  return loc ? loc.list[loc.index] : null;
}

/** 把 dragId 移到 targetId 的前面、後面或底下（最後一個）。不合法時回傳 null。 */
export function moveNode(tree: MenuNode[], dragId: number, targetId: number, pos: DropPosition): MenuNode[] | null {
  if (isWithin(tree, dragId, targetId)) return null;
  const next = clone(tree);
  const from = locate(next, dragId)!;
  const [node] = from.list.splice(from.index, 1);
  const to = locate(next, targetId);
  if (!to) return null;
  if (pos === "inside") to.list[to.index].children.push(node);
  else to.list.splice(pos === "before" ? to.index : to.index + 1, 0, node);
  return next;
}

/** 鍵盤 / 選單操作：上移、下移、升一層（移到上層的後面）、降一層（放進前一個項目的最後）。 */
export function shiftNode(tree: MenuNode[], id: number, op: "up" | "down" | "outdent" | "indent"): MenuNode[] | null {
  const loc = locate(tree, id);
  if (!loc) return null;
  const { list, index, parent } = loc;
  switch (op) {
    case "up":
      return index > 0 ? moveNode(tree, id, list[index - 1].id, "before") : null;
    case "down":
      return index < list.length - 1 ? moveNode(tree, id, list[index + 1].id, "after") : null;
    case "outdent":
      return parent ? moveNode(tree, id, parent.id, "after") : null;
    case "indent":
      return index > 0 ? moveNode(tree, id, list[index - 1].id, "inside") : null;
  }
}

/** 排序 API 的格式：[{ id, children: [...] }]。 */
export function toOrder(tree: MenuNode[]): { id: number; children: unknown[] }[] {
  return tree.map((n) => ({ id: n.id, children: toOrder(n.children) }));
}

/** 攤平成 [節點, 深度]，供上層選單的下拉選項使用。 */
export function flatten(tree: MenuNode[], depth = 0): [MenuNode, number][] {
  return tree.flatMap((n) => [[n, depth] as [MenuNode, number], ...flatten(n.children, depth + 1)]);
}
