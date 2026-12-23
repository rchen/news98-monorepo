/**
 * GET /programs 的一筆節目。日期與時間都是台灣時間：
 * start_date "YYYY-MM-DD"、start_time / end_time "HH:mm"、start_dt / end_dt "YYYY-MM-DD HH:mm:ss"。
 */
export type Program = {
  id: number;
  title: string;
  emcee: string;
  start_date: string;
  start_time: string;
  end_time: string;
  start_dt: string;
  end_dt: string;
  during: number;
  pwdt_id: string;
  live_link: string;
  spotify_link: string;
  podcast_link: string;
  kkbox_link: string;
  image: string;
  image_url: string;
  rundown: string;
  ad_id: number | null;
  ad_title: string;
  ad_deleted: boolean;
  created_at: string;
  updated_at: string;
};

/** 週的資訊：日期皆為台灣時間 "YYYY-MM-DD"（週日起算）。 */
export type WeekInfo = {
  start: string;
  end: string;
  previous: string;
  next: string;
  /** 上一週未刪除的節目數（這週是空白週時才有意義）。 */
  previous_count: number;
  /** 整週已經過去，不能產生。 */
  past: boolean;
};

export type AdOption = { id: number; title: string; deleted?: boolean };

const TAIPEI = "Asia/Taipei";

/** 目前的台灣時間 "YYYY-MM-DD HH:mm:ss"，可以直接和 start_dt / end_dt 比較字串大小。 */
export function taipeiNow(): string {
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone: TAIPEI,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hourCycle: "h23",
  }).formatToParts(new Date());
  const get = (t: string) => parts.find((p) => p.type === t)?.value ?? "00";
  return `${get("year")}-${get("month")}-${get("day")} ${get("hour")}:${get("minute")}:${get("second")}`;
}

/** "YYYY-MM-DD" 加減天數（純日期運算，不受瀏覽器時區影響）。 */
export function addDays(date: string, days: number): string {
  const [y, m, d] = date.split("-").map(Number);
  return new Date(Date.UTC(y, m - 1, d + days)).toISOString().slice(0, 10);
}

export const WEEKDAYS = ["星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"];

/** 週曆頁網址。 */
export const weekHref = (date: string) => `/programs/?week=${date}`;
