import { describe, expect, it } from "vitest";
import { formatMeasured, formatMinutes, listNames, measured, niceCeil, parseDay } from "./format";

describe("formatMinutes", () => {
  it("uses minutes under an hour, a decimal under ten hours, whole hours above", () => {
    expect(formatMinutes(45)).toBe("45 min");
    expect(formatMinutes(120)).toBe("2 h");
    expect(formatMinutes(372)).toBe("6.2 h");
    expect(formatMinutes(2585)).toBe("43 h");
  });
});

describe("measured", () => {
  it("counts plays, or hours of running time", () => {
    const a = { plays: 3, minutes: 150 };
    expect(measured(a, "plays")).toBe(3);
    expect(measured(a, "time")).toBe(2.5);
    expect(formatMeasured(1, "plays")).toBe("1 play");
    expect(formatMeasured(2.5, "time")).toBe("2.5 h");
  });
});

describe("niceCeil", () => {
  it("gives an axis a round top at or above the largest value", () => {
    expect(niceCeil(0)).toBe(1);
    expect(niceCeil(1)).toBe(2);
    expect(niceCeil(3)).toBe(4);
    expect(niceCeil(6)).toBe(10);
    expect(niceCeil(16)).toBe(20);
    expect(niceCeil(23)).toBe(25);
    expect(niceCeil(120)).toBe(200);
  });
});

describe("parseDay", () => {
  it("reads a day as that day here, not as midnight UTC", () => {
    const d = parseDay("2026-11-30");
    expect([d.getFullYear(), d.getMonth(), d.getDate()]).toEqual([2026, 10, 30]);
  });
});

describe("listNames", () => {
  it("names up to two people and counts the rest", () => {
    expect(listNames([])).toBe("");
    expect(listNames(["Sam"])).toBe("Sam");
    expect(listNames(["Sam", "Dana"])).toBe("Sam and Dana");
    expect(listNames(["Sam", "Dana", "Ali", "Kit"])).toBe("Sam, Dana and 2 more");
  });
});
