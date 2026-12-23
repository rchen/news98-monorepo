"use client";

import { Suspense, useRef, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { toast } from "sonner";
import {
  ChevronLeftIcon,
  ChevronRightIcon,
  CopyPlusIcon,
  DownloadIcon,
  PlusIcon,
  UploadIcon,
  XIcon,
} from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { ErrorState, LoadingState } from "@/components/states";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { useConfirm } from "@/components/confirm-dialog";
import { useApi } from "@/hooks/use-api";
import { api, API_BASE, ApiError, errorMessage } from "@/lib/api";
import { cn } from "@/lib/utils";
import { addDays, taipeiNow, weekHref, WEEKDAYS, type Program, type WeekInfo } from "./types";

// 節目週曆（規格 §7.3.1）：7 天 × 24 小時（台灣時間），週放在網址 ?week=YYYY-MM-DD，可以任意前後移動（修正規格 §13 #3）。
export default function ProgramsPage() {
  return (
    <Suspense fallback={<LoadingState />}>
      <Programs />
    </Suspense>
  );
}

type ImportResult = {
  updated: number;
  unchanged: number;
  skipped: { row: number; id: string; reason: string }[];
};

function Programs() {
  const week = useSearchParams().get("week") ?? "";
  const path = `/programs${week ? `?week=${encodeURIComponent(week)}` : ""}`;
  const { data, error, errorStatus, reload } = useApi<{ week: WeekInfo; data: Program[] }>(path);
  const [importResult, setImportResult] = useState<ImportResult | null>(null);
  const info = data?.week;

  return (
    <>
      <PageHeader
        title="節目週曆"
        description="時間為台灣時間。App 依這裡的節目顯示節目表與目前播出的節目。"
        actions={
          info && (
            <>
              <ImportButton
                onDone={(r) => {
                  setImportResult(r);
                  reload();
                }}
              />
              <ExportButton week={info.start} />
              <Button nativeButton={false} render={<Link href={`/programs/new/?date=${defaultNewDate(info)}`} />}>
                <PlusIcon />
                新增
              </Button>
            </>
          )
        }
      />
      {importResult && <ImportResultCard result={importResult} onClose={() => setImportResult(null)} />}
      {error ? (
        <ErrorState message={error} status={errorStatus} onRetry={reload} />
      ) : !data || !info ? (
        <LoadingState />
      ) : (
        <div className="space-y-3">
          <WeekNav info={info} />
          {data.data.length === 0 ? <EmptyWeek info={info} onCopied={reload} /> : <WeekGrid info={info} programs={data.data} />}
        </div>
      )}
    </>
  );
}

/** 新增節目的預設日期：本週是今天，其他週是週日。 */
function defaultNewDate(info: WeekInfo): string {
  const today = taipeiNow().slice(0, 10);
  return today >= info.start && today <= info.end ? today : info.start;
}

/** "YYYY-MM-DD" → "MM/DD"。 */
const md = (d: string) => `${d.slice(5, 7)}/${d.slice(8, 10)}`;

function WeekNav({ info }: { info: WeekInfo }) {
  const today = taipeiNow().slice(0, 10);
  const isThisWeek = today >= info.start && today <= info.end;
  return (
    <div className="flex flex-wrap items-center gap-2">
      <div className="flex items-center gap-1">
        <Button variant="outline" size="icon" aria-label="上一週" nativeButton={false} render={<Link href={weekHref(info.previous)} />}>
          <ChevronLeftIcon />
        </Button>
        <Button variant="outline" disabled={isThisWeek} nativeButton={false} render={<Link href="/programs/" />}>
          本週
        </Button>
        <Button variant="outline" size="icon" aria-label="下一週" nativeButton={false} render={<Link href={weekHref(info.next)} />}>
          <ChevronRightIcon />
        </Button>
      </div>
      <h2 className="text-base font-medium">
        {info.start.slice(0, 4)}/{md(info.start)} – {md(info.end)}
        {isThisWeek && <span className="text-muted-foreground ml-2 text-sm font-normal">本週</span>}
      </h2>
    </div>
  );
}

/** 空白週：可以複製上一週（規格 §7.3.4）。 */
function EmptyWeek({ info, onCopied }: { info: WeekInfo; onCopied: () => void }) {
  const confirm = useConfirm();
  const [copying, setCopying] = useState(false);
  const copy = async () => {
    const ok = await confirm({
      title: `複製上一週的 ${info.previous_count} 個節目？`,
      description: `把 ${md(info.previous)} 那一週的節目複製到這一週，時間各加 7 天。直播、Podcast、Spotify 連結不會複製。`,
      confirmLabel: "產生",
    });
    if (!ok) return;
    setCopying(true);
    try {
      const r = await api<{ created: number }>("/programs/copy-week", { method: "POST", body: JSON.stringify({ week: info.start }) });
      toast.success(`已產生 ${r.created} 個節目`);
      onCopied();
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setCopying(false);
    }
  };

  let note: string;
  if (info.past) note = "這一週已經過去，不能產生。";
  else if (info.previous_count === 0) note = "上一週也沒有節目，請用「新增」逐一建立。";
  else note = `可以複製上一週的 ${info.previous_count} 個節目。`;

  return (
    <Card>
      <CardContent className="flex flex-col items-center gap-3 py-10 text-center">
        <p className="font-medium">這一週沒有節目</p>
        <p className="text-muted-foreground text-sm">{note}</p>
        {!info.past && info.previous_count > 0 && (
          <Button onClick={copy} disabled={copying}>
            <CopyPlusIcon />
            {copying ? "產生中…" : "產生"}
          </Button>
        )}
      </CardContent>
    </Card>
  );
}

const HOURS = Array.from({ length: 24 }, (_, h) => String(h).padStart(2, "0"));

function WeekGrid({ info, programs }: { info: WeekInfo; programs: Program[] }) {
  const days = Array.from({ length: 7 }, (_, i) => addDays(info.start, i));
  const now = taipeiNow();
  const today = now.slice(0, 10);
  // 依開始的日期與小時分格（已依開始時間排序）
  const cells = new Map<string, Program[]>();
  for (const p of programs) {
    const key = `${p.start_date} ${p.start_time.slice(0, 2)}`;
    cells.set(key, [...(cells.get(key) ?? []), p]);
  }

  return (
    <div className="overflow-x-auto rounded-lg border">
      <table className="w-full min-w-[56rem] table-fixed border-collapse text-sm">
        <thead className="bg-muted/50 sticky top-0 z-10">
          <tr>
            <th className="w-16 border-b p-2" />
            {days.map((d, i) => (
              <th
                key={d}
                className={cn("border-b border-l p-2 text-left font-medium", d === today && "bg-primary/10")}
                aria-current={d === today ? "date" : undefined}
              >
                <div>{md(d)}</div>
                <div className="text-muted-foreground text-xs font-normal">{WEEKDAYS[i]}</div>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {HOURS.map((h) => (
            <tr key={h}>
              <th scope="row" className="text-muted-foreground border-b p-2 text-right align-top text-xs font-normal tabular-nums">
                {h}:00
              </th>
              {days.map((d) => {
                const list = cells.get(`${d} ${h}`) ?? [];
                return (
                  <td key={d} className={cn("group relative h-12 border-b border-l p-1 align-top", d === today && "bg-primary/5")}>
                    <div className="space-y-1">
                      {list.map((p) => (
                        <ProgramChip key={p.id} p={p} onAir={p.start_dt <= now && now < p.end_dt} />
                      ))}
                    </div>
                    <Link
                      href={`/programs/new/?date=${d}&time=${h}:00`}
                      aria-label={`新增 ${md(d)} ${h}:00 的節目`}
                      className="text-muted-foreground hover:text-foreground focus-visible:ring-ring absolute right-1 bottom-1 hidden rounded p-0.5 group-hover:block focus-visible:block focus-visible:ring-2"
                    >
                      <PlusIcon className="size-3.5" />
                    </Link>
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function ProgramChip({ p, onAir }: { p: Program; onAir: boolean }) {
  return (
    <Link
      href={`/programs/edit/?id=${p.id}`}
      className={cn(
        "bg-card hover:bg-accent focus-visible:ring-ring block rounded border px-1.5 py-1 leading-tight focus-visible:ring-2 focus-visible:outline-none",
        onAir && "border-primary ring-primary/30 ring-2",
      )}
      title={`${p.start_time}–${p.end_time} ${p.title}${p.emcee ? `（${p.emcee}）` : ""}`}
    >
      <div className="text-muted-foreground text-xs tabular-nums">
        {p.start_time}–{p.end_time}
        {onAir && <span className="text-primary ml-1 font-medium">播出中</span>}
      </div>
      <div className="truncate font-medium">{p.title}</div>
      {p.emcee && <div className="text-muted-foreground truncate text-xs">{p.emcee}</div>}
    </Link>
  );
}

/** 匯出 Excel：要帶 cookie，失敗時顯示 API 的錯誤訊息（例如沒有權限），所以用 fetch 而不是直接連結。 */
function ExportButton({ week }: { week: string }) {
  const [busy, setBusy] = useState(false);
  const download = async () => {
    setBusy(true);
    try {
      const res = await fetch(`${API_BASE}/program/export?week=${week}`, { credentials: "same-origin" });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new ApiError(res.status, body.error ?? `HTTP ${res.status}`);
      }
      const url = URL.createObjectURL(await res.blob());
      const a = document.createElement("a");
      a.href = url;
      a.download = `program-${week}.xlsx`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Button variant="outline" onClick={download} disabled={busy}>
      <DownloadIcon />
      匯出 Excel
    </Button>
  );
}

/** 匯入 Excel（規格 §7.3.7）：A 欄 id、C 名稱、D 主持人、E Rundown，有值才覆蓋。 */
function ImportButton({ onDone }: { onDone: (r: ImportResult) => void }) {
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const upload = async (file: File) => {
    setBusy(true);
    const form = new FormData();
    form.append("file", file);
    try {
      const r = await api<ImportResult>("/program/import", { method: "POST", body: form });
      toast.success(`已更新 ${r.updated} 個節目`);
      onDone(r);
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setBusy(false);
      if (input.current) input.current.value = "";
    }
  };
  return (
    <>
      <input
        ref={input}
        type="file"
        accept=".xlsx,.csv"
        className="hidden"
        onChange={(e) => e.target.files?.[0] && upload(e.target.files[0])}
      />
      <Button variant="outline" onClick={() => input.current?.click()} disabled={busy}>
        <UploadIcon />
        {busy ? "匯入中…" : "匯入 Excel"}
      </Button>
    </>
  );
}

function ImportResultCard({ result, onClose }: { result: ImportResult; onClose: () => void }) {
  return (
    <Card className="mb-4">
      <CardContent className="space-y-2 text-sm">
        <div className="flex items-start justify-between gap-2">
          <p>
            匯入完成：更新 {result.updated} 個、沒有變更 {result.unchanged} 個
            {result.skipped.length > 0 && `、略過 ${result.skipped.length} 列`}。
          </p>
          <Button variant="ghost" size="icon-sm" aria-label="關閉" onClick={onClose}>
            <XIcon />
          </Button>
        </div>
        {result.skipped.length > 0 && (
          <ul className="text-muted-foreground list-disc space-y-0.5 pl-5">
            {result.skipped.map((s) => (
              <li key={s.row}>
                第 {s.row} 列{s.id && `（id ${s.id}）`}：{s.reason}
              </li>
            ))}
          </ul>
        )}
      </CardContent>
    </Card>
  );
}
