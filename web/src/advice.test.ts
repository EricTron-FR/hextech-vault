import { describe, expect, test } from "vitest";
import { monthsLeft, tabFromQuery } from "./advice";

describe("advice", () => {
  test("whole months left before the rotation", () => {
    expect(monthsLeft("2028-01-01", "2026-12-18")).toBe(12);
    expect(monthsLeft("2027-03-05", "2027-01-04")).toBe(2);
    expect(monthsLeft("2026-12-01", "2026-12-18")).toBe(0);
  });
  test("the tab comes from the address", () => {
    expect(tabFromQuery("?onglet=vendre")).toBe("vendre");
    expect(tabFromQuery("?onglet=bilan")).toBe("bilan");
    expect(tabFromQuery("")).toBe("acheter");
    expect(tabFromQuery("?onglet=n-importe")).toBe("acheter");
  });
});
