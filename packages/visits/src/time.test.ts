import { makeWords } from "@gatepass/language";
import { describe, expect, it } from "vitest";

import { dayAt, fromInstant, sameClock, toInstant, visitTime, zoneName } from "./time";

describe("times at a location", () => {
  it.each([
    ["2027-01-31", "09:30", "Asia/Kolkata", "2027-01-31T04:00:00.000Z"],
    ["2027-01-31", "00:10", "Asia/Kolkata", "2027-01-30T18:40:00.000Z"],
    ["2027-01-31", "09:30", "America/New_York", "2027-01-31T14:30:00.000Z"],
    // Clocks go forward on 14 March 2027 and back on 7 November.
    ["2027-03-14", "01:30", "America/New_York", "2027-03-14T06:30:00.000Z"],
    ["2027-03-14", "03:30", "America/New_York", "2027-03-14T07:30:00.000Z"],
    ["2027-11-07", "09:00", "America/New_York", "2027-11-07T14:00:00.000Z"],
  ])("reads %s %s in %s and back", (day, time, zone, instant) => {
    expect(toInstant(day, time, zone)).toBe(instant);
    expect(fromInstant(instant, zone)).toEqual({ day, time });
  });

  it("refuses what is not a time", () => {
    expect(toInstant("", "09:30", "UTC")).toBeUndefined();
    expect(toInstant("2027-01-31", "", "UTC")).toBeUndefined();
    expect(toInstant("", "", "UTC")).toBeUndefined();
    expect(toInstant("2027-02-41", "09:30", "UTC")).toBeUndefined();
  });

  it("knows a zone by its clock, not by its name", () => {
    expect(sameClock("Asia/Kolkata", "Asia/Calcutta")).toBe(true);
    expect(sameClock("Asia/Kolkata", "Asia/Dubai")).toBe(false);
    // They agree for a part of the year only.
    expect(sameClock("Europe/London", "Africa/Abidjan")).toBe(false);
  });

  it("names a zone as people do", () => {
    expect(zoneName("Asia/Kolkata")).toBe("India Standard Time");
    expect(zoneName("Asia/Kolkata", makeWords("hi", {}))).toBe("भारतीय मानक समय");
  });

  it("names the second day only if there is one", () => {
    const days = (text: string) => text.match(/Jan/g)?.length;
    const start = "2027-01-01T04:30:00Z";
    expect(days(visitTime(start, "2027-01-01T05:30:00Z", "Asia/Kolkata"))).toBe(1);
    expect(days(visitTime(start, "2027-01-02T05:30:00Z", "Asia/Kolkata"))).toBe(2);
  });

  it("names the days around today by the calendar at the location", () => {
    const now = Date.parse("2027-01-01T20:00:00Z"); // It is 2 January in India.
    const name = (instant: string) => dayAt(instant, "Asia/Kolkata", now);
    expect(name("2027-01-01T18:00:00Z")).toBe("Yesterday");
    expect(name("2027-01-01T19:00:00Z")).toBe("Today");
    expect(name("2027-01-02T19:00:00Z")).toBe("Tomorrow");
    expect(name("2027-01-08T10:00:00Z")).toMatch(/Jan/);
    expect(name("2027-01-08T10:00:00Z")).not.toMatch(/2027/);
    expect(name("2026-12-08T10:00:00Z")).toMatch(/2026/);
  });
});
