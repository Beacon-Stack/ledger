import type { Amount } from "@/api/stats";

/** How the amount watched is counted on a page. */
export type Measure = "plays" | "time";

/** "45 min", "9.5 h", "38 h". */
export function formatMinutes(minutes: number): string {
  if (minutes < 60) return `${Math.round(minutes)} min`;
  const hours = minutes / 60;
  if (hours < 10) return `${Number(hours.toFixed(1))} h`;
  return `${Math.round(hours).toLocaleString()} h`;
}

export function formatPlays(n: number): string {
  return `${n.toLocaleString()} ${n === 1 ? "play" : "plays"}`;
}

/** An amount as a number on the chosen measure: plays, or hours. */
export function measured(a: Amount, measure: Measure): number {
  return measure === "plays" ? a.plays : a.minutes / 60;
}

/** A measured value in words: "3 plays" or "2.4 h". */
export function formatMeasured(value: number, measure: Measure): string {
  return measure === "plays" ? formatPlays(Math.round(value)) : formatMinutes(value * 60);
}

/** The smallest "round" number at or above v, for the top of an axis. */
export function niceCeil(v: number): number {
  if (v <= 0) return 1;
  if (v <= 4) return Math.ceil(v / 2) * 2 || 2;
  const magnitude = 10 ** Math.floor(Math.log10(v));
  for (const step of [1, 2, 2.5, 5, 10]) {
    if (step * magnitude >= v) return step * magnitude;
  }
  return 10 * magnitude;
}

/** A YYYY-MM-DD day as a local date (new Date(string) would read it as UTC). */
export function parseDay(day: string): Date {
  const [y, m, d] = day.split("-").map(Number);
  return new Date(y, (m ?? 1) - 1, d ?? 1);
}

export function formatDay(day: string, withWeekday = false): string {
  return parseDay(day).toLocaleDateString(undefined, {
    day: "numeric",
    month: "short",
    ...(withWeekday ? { weekday: "short" } : {}),
  });
}

/** "8 pm" in the viewer's own convention. */
export function formatHour(hour: number): string {
  return new Date(2000, 0, 1, hour).toLocaleTimeString(undefined, { hour: "numeric" });
}

export const WEEKDAYS = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];
export const WEEKDAY_NAMES = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];

export function pad2(n: number | undefined): string {
  return String(n ?? 0).padStart(2, "0");
}

/** "Sam", "Sam and Dana", "Sam, Dana and 2 more". */
export function listNames(names: string[]): string {
  if (names.length <= 1) return names[0] ?? "";
  if (names.length === 2) return `${names[0]} and ${names[1]}`;
  return `${names[0]}, ${names[1]} and ${names.length - 2} more`;
}
