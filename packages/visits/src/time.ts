import { english, type Words } from "@gatepass/language";

/*
 * A visit happens at a place, so its time is shown and entered as clocks show it there,
 * wherever the person who looks at it is.
 */

/** Wall-clock time minus UTC at a moment, in milliseconds. */
function offset(moment: number, zone: string) {
  const parts = new Intl.DateTimeFormat("en", {
    timeZone: zone,
    hourCycle: "h23",
    year: "numeric",
    month: "numeric",
    day: "numeric",
    hour: "numeric",
    minute: "numeric",
    second: "numeric",
  }).formatToParts(moment);
  const get = (type: string) => Number(parts.find((part) => part.type === type)!.value);
  const wall = Date.UTC(
    get("year"),
    get("month") - 1,
    get("day"),
    get("hour"),
    get("minute"),
    get("second"),
  );
  return wall - Math.floor(moment / 1000) * 1000;
}

/** The moment at which clocks in a zone show a day (2027-01-31) and a time (09:30). */
export function toInstant(day: string, time: string, zone: string): string | undefined {
  // Engines make something of half a date, such as the year 2000 of nothing at all.
  if (!/^\d{4}-\d\d-\d\d$/.test(day) || !/^\d\d:\d\d$/.test(time)) return undefined;
  const wall = Date.parse(`${day}T${time}:00Z`);
  if (Number.isNaN(wall)) return undefined;
  // The second step corrects a first guess on the other side of a clock change.
  const guess = wall - offset(wall, zone);
  return new Date(wall - offset(guess, zone)).toISOString();
}

/** The day and the time that clocks in a zone show at a moment, for input fields. */
export function fromInstant(instant: string | number, zone: string) {
  const moment = new Date(instant).getTime();
  const [day = "", time = ""] = new Date(moment + offset(moment, zone)).toISOString().split("T");
  return { day, time: time.slice(0, 5) };
}

/** The day that a calendar in a zone shows now. */
export const todayAt = (zone: string) => fromInstant(Date.now(), zone).day;

/** Whether clocks in two zones agree now and half a year from now. One zone can have two names. */
export const sameClock = (one: string, other: string) =>
  [0, 182].every((days) => {
    const moment = Date.now() + days * 86_400_000;
    return offset(moment, one) === offset(moment, other);
  });

const dayFormat = { weekday: "short", day: "numeric", month: "short" } as const;
const timeFormat = { hour: "2-digit", minute: "2-digit" } as const;

/** What people call a time zone, such as India Standard Time. */
export const zoneName = (zone: string, { locale }: Words = english) =>
  new Intl.DateTimeFormat(locale, { timeZone: zone, timeZoneName: "longGeneric" })
    .formatToParts()
    .find((part) => part.type === "timeZoneName")!.value;

export const timeAt = (instant: string, zone: string, { locale }: Words = english) =>
  new Date(instant).toLocaleTimeString(locale, { ...timeFormat, timeZone: zone });

export const momentAt = (instant: string, zone: string, { locale }: Words = english) =>
  new Date(instant).toLocaleString(locale, { ...dayFormat, ...timeFormat, timeZone: zone });

/** "Today", "Tomorrow" or, for example, "Fri, 1 Jan". The year shows if it is another one. */
export function dayAt(instant: string, zone: string, now = Date.now()) {
  const { day } = fromInstant(instant, zone);
  const today = fromInstant(now, zone).day;
  const distance = Math.round((Date.parse(day) - Date.parse(today)) / 86_400_000);
  const near = { "-1": "Yesterday", "0": "Today", "1": "Tomorrow" }[String(distance)];
  if (near) return near;
  return new Date(instant).toLocaleDateString(english.locale, {
    ...dayFormat,
    ...(day.slice(0, 4) !== today.slice(0, 4) && { year: "numeric" }),
    timeZone: zone,
  });
}

/** For example "Fri, 1 Jan, 10:00 to 11:00". */
export function visitTime(start: string, end: string, zone: string, words = english) {
  const sameDay = fromInstant(start, zone).day === fromInstant(end, zone).day;
  return words.t("{start} to {end}", {
    start: momentAt(start, zone, words),
    end: (sameDay ? timeAt : momentAt)(end, zone, words),
  });
}
