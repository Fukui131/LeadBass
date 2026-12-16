import { phrases } from "./content.ts";

export function menuName(id: string) {
  return phrases.find((phrase) => phrase.id === id)?.title ?? "公開終了 · " + id;
}

export function durationText(seconds: number) {
  const hours = Math.floor(seconds / 3600);
  return (
    (hours ? hours + "時間" : "") + Math.floor((seconds % 3600) / 60) + "分" + (seconds % 60) + "秒"
  );
}

export function deviceZone() {
  try {
    const name = Intl.DateTimeFormat().resolvedOptions().timeZone;
    if (name) return name;
  } catch {
    // No device region available.
  }
  return "Asia/Tokyo";
}

export function localTime(iso: string) {
  const zone = deviceZone();
  return new Intl.DateTimeFormat("ja-JP", {
    timeZone: zone,
    dateStyle: "long",
    timeStyle: "medium",
  }).format(new Date(iso));
}
