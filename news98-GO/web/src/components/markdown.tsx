import { Fragment, type ReactNode } from "react";
import { cn } from "@/lib/utils";

/**
 * 精簡的 Markdown 顯示（首頁的 News98.md 用）：標題、項目清單、編號清單、段落、
 * 連結 [文字](網址)、**粗體**、`程式碼`。輸出 React 元素，不使用 innerHTML，
 * 連結只接受 http(s)、mailto 與站內路徑。需要表格、圖片等語法時再改用完整的 Markdown 套件。
 */
export function Markdown({ source, className }: { source: string; className?: string }) {
  return <div className={cn("space-y-4 text-sm leading-relaxed", className)}>{parseBlocks(source)}</div>;
}

type Block =
  | { kind: "heading"; level: number; text: string }
  | { kind: "list"; ordered: boolean; items: string[] }
  | { kind: "paragraph"; text: string };

const HEADING = /^(#{1,6})\s+(.*)$/;
const BULLET = /^\s*[*+-]\s+(.*)$/;
const NUMBERED = /^\s*\d+[.)]\s+(.*)$/;

function parseBlocks(source: string): ReactNode[] {
  const blocks: Block[] = [];
  let para: string[] = [];
  const flush = () => {
    if (para.length) blocks.push({ kind: "paragraph", text: para.join(" ") });
    para = [];
  };
  for (const raw of source.replace(/\r\n/g, "\n").split("\n")) {
    const line = raw.trimEnd();
    let m: RegExpMatchArray | null;
    if (line.trim() === "") {
      // 空行結束段落；清單中間的空行不結束清單（News98.md 的項目之間有空行）。
      flush();
    } else if ((m = line.match(HEADING))) {
      flush();
      blocks.push({ kind: "heading", level: m[1].length, text: m[2] });
    } else if ((m = line.match(BULLET)) || (m = line.match(NUMBERED))) {
      flush();
      const ordered = !BULLET.test(line);
      const last = blocks.at(-1);
      if (last?.kind === "list" && last.ordered === ordered) last.items.push(m[1]);
      else blocks.push({ kind: "list", ordered, items: [m[1]] });
    } else {
      para.push(line.trim());
    }
  }
  flush();

  return blocks.map((b, i) => {
    switch (b.kind) {
      case "heading": {
        const size = ["text-2xl", "text-xl", "text-lg", "text-base", "text-sm", "text-sm"][b.level - 1];
        const Tag = `h${b.level}` as "h1";
        return (
          <Tag key={i} className={cn("font-semibold tracking-tight", size, i > 0 && "pt-2")}>
            {inline(b.text)}
          </Tag>
        );
      }
      case "list": {
        const Tag = b.ordered ? "ol" : "ul";
        return (
          <Tag key={i} className={cn("space-y-1.5 pl-5", b.ordered ? "list-decimal" : "list-disc")}>
            {b.items.map((item, j) => (
              <li key={j}>{inline(item)}</li>
            ))}
          </Tag>
        );
      }
      case "paragraph":
        return <p key={i}>{inline(b.text)}</p>;
    }
  });
}

const INLINE = /\[([^\]]+)\]\(([^)\s]+)\)|\*\*([^*]+)\*\*|`([^`]+)`/g;

function inline(text: string): ReactNode {
  const out: ReactNode[] = [];
  let last = 0;
  for (const m of text.matchAll(INLINE)) {
    out.push(text.slice(last, m.index));
    const key = m.index;
    if (m[1] !== undefined) {
      const href = safeHref(m[2]);
      const external = /^https?:/i.test(m[2]);
      out.push(
        href ? (
          <a
            key={key}
            href={href}
            className="text-primary font-medium underline underline-offset-4"
            {...(external ? { target: "_blank", rel: "noreferrer" } : {})}
          >
            {m[1]}
          </a>
        ) : (
          <Fragment key={key}>{m[1]}</Fragment>
        ),
      );
    } else if (m[3] !== undefined) {
      out.push(<strong key={key}>{m[3]}</strong>);
    } else {
      out.push(
        <code key={key} className="bg-muted rounded px-1 py-0.5 text-xs">
          {m[4]}
        </code>,
      );
    }
    last = m.index + m[0].length;
  }
  out.push(text.slice(last));
  return out;
}

/** 只允許 http(s)、mailto 與站內路徑，避免 javascript: 之類的連結。 */
function safeHref(href: string): string | null {
  if (/^(https?:|mailto:)/i.test(href) || href.startsWith("/")) return href;
  return null;
}
