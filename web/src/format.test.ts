import { describe, expect, it } from "vitest";
import { chartTimes, reading, shortDay } from "./format";

const today = new Date("2026-12-06T10:00:00");

describe("a reading of prices", () => {
  it("is told by its day, with or without the minute its file came out", () => {
    expect(shortDay("2026-12-05", today)).toBe("5 déc.");
    expect(shortDay("2026-12-05T21:14", today)).toBe("5 déc.");
    expect(shortDay("", today)).toBe("—");
  });
  it("is told with its hour when it has one", () => {
    expect(reading("2026-12-05T21:14", today)).toBe("5 déc. à 21 h 14");
    expect(reading("2026-12-05T00:53", today)).toBe("5 déc. à 0 h 53");
    expect(reading("2026-12-05", today)).toBe("5 déc.");
    expect(reading("", today)).toBe("—");
  });
});

describe("the times of a curve", () => {
  it("stay plain days when every point is one", () => {
    expect(chartTimes(["2026-12-04", "2026-12-05"])).toEqual(["2026-12-04", "2026-12-05"]);
  });
  it("become moments, in order, as soon as one point has an hour", () => {
    const t = chartTimes(["2026-12-05", "2026-12-05T00:53", "2026-12-05T21:14"]) as number[];
    expect(t[1] - t[0]).toBe(53 * 60);
    expect(t[2] - t[1]).toBe((20 * 60 + 21) * 60);
    expect(t[0]).toBe(Date.UTC(2026, 11, 5) / 1000);
  });
});
