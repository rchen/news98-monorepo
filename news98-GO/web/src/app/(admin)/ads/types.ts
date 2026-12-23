/** 廣告類型（規格 §7.2.1），對應網址的 ?type=。 */
export type AdType = "boot" | "program" | "program_top";

export const AD_TYPES: { value: AdType; label: string; description: string }[] = [
  { value: "boot", label: "大廳廣告", description: "App 開啟時顯示，依起訖時間決定是否播放" },
  { value: "program", label: "節目廣告", description: "綁定在節目上，沒有起訖時間" },
  { value: "program_top", label: "節目上方廣告", description: "顯示在節目表上方，依起訖時間決定是否播放" },
];

/** 網址的 type 轉成 AdType；空值為 boot，未知的值回傳 null。 */
export function parseAdType(v: string | null): AdType | null {
  if (!v) return "boot";
  return AD_TYPES.some((t) => t.value === v) ? (v as AdType) : null;
}

export function adTypeLabel(t: AdType): string {
  return AD_TYPES.find((x) => x.value === t)?.label ?? t;
}

export type AdStatus = "upcoming" | "active" | "ended" | "";

export const AD_STATUS_LABELS: Record<Exclude<AdStatus, "">, string> = {
  upcoming: "未開始",
  active: "進行中",
  ended: "已結束",
};

/**
 * GET /ads 的一列。start_datetime、end_datetime 是台灣時間 "YYYY-MM-DD HH:00:00"（節目廣告固定 1970-01-01）。
 * status 只有大廳與節目上方廣告有；program_count 是使用這個節目廣告的節目數。
 */
export type Ad = {
  id: number;
  type: AdType;
  title: string;
  image: string;
  image_url: string;
  link: string;
  start_datetime: string;
  end_datetime: string;
  status: AdStatus;
  program_count: number;
  created_at: string;
  updated_at: string;
};
