import { expect, test } from "vitest";
import { sheetLayout } from "./sheet";

test("a sheet is as wide as its columns and as tall as its rows, under a header", () => {
  const l = sheetLayout(14, 6);
  expect(l.cols).toBe(6);
  expect(l.rows).toBe(3);
  expect(l.width).toBe(l.pad * 2 + 6 * l.tile + 5 * l.gap);
  expect(l.height).toBe(l.header + 3 * l.cell + l.pad);
  expect(l.at(7)).toEqual({ x: l.pad + l.tile + l.gap, y: l.header + l.cell });
});

test("few cards do not leave empty columns, and a huge sheet is scaled to stay drawable", () => {
  expect(sheetLayout(2, 6).cols).toBe(2);
  expect(sheetLayout(0, 6).rows).toBe(0);
  const big = sheetLayout(900, 6);
  expect(big.width * big.scale * big.height * big.scale).toBeLessThanOrEqual(16_000_000);
  expect(sheetLayout(14, 6).scale).toBe(1);
});
