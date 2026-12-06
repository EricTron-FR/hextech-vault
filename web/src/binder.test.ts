import { expect, test } from "vitest";
import { pageCount, pocketsOf, shift } from "./binder";

test("a page shows its pockets, the empty ones included", () => {
  const keys = ["a", "b", "c", "d"];
  expect(pocketsOf(keys, 0, 3)).toEqual(["a", "b", "c"]);
  expect(pocketsOf(keys, 1, 3)).toEqual(["d", null, null]);
  expect(pocketsOf(keys, 5, 3)).toEqual([null, null, null]);
});

test("an empty binder still has one page", () => {
  expect(pageCount(0, 9)).toBe(1);
  expect(pageCount(9, 9)).toBe(1);
  expect(pageCount(10, 9)).toBe(2);
});

test("a card moves one pocket at a time and stops at the ends", () => {
  expect(shift(["a", "b", "c"], "b", -1)).toEqual(["b", "a", "c"]);
  expect(shift(["a", "b", "c"], "b", 1)).toEqual(["a", "c", "b"]);
  expect(shift(["a", "b", "c"], "a", -1)).toEqual(["a", "b", "c"]);
  expect(shift(["a", "b", "c"], "c", 1)).toEqual(["a", "b", "c"]);
  expect(shift(["a", "b"], "zz", 1)).toEqual(["a", "b"]);
});

import { moveBefore } from "./binder";

test("a card is dropped before another, or at the end", () => {
  expect(moveBefore(["a", "b", "c", "d"], "d", "b")).toEqual(["a", "d", "b", "c"]);
  expect(moveBefore(["a", "b", "c", "d"], "a", "d")).toEqual(["b", "c", "a", "d"]);
  expect(moveBefore(["a", "b", "c"], "a", null)).toEqual(["b", "c", "a"]);
  expect(moveBefore(["a", "b", "c"], "b", "b")).toEqual(["a", "b", "c"]);
  expect(moveBefore(["a", "b"], "zz", "a")).toEqual(["a", "b"]);
});

import { bySetOrder } from "./binder";

test("a binder sorts by set in release order, then by number", () => {
  const info = new Map([
    ["sfd-002", { set: "SFD", n: 2, number: "002" }],
    ["ogn-010a", { set: "OGN", n: 10, number: "010a" }],
    ["ogn-010", { set: "OGN", n: 10, number: "010" }],
    ["ogn-003", { set: "OGN", n: 3, number: "003" }],
    ["prm-001", { set: "PRM", n: 1, number: "001" }],
  ]);
  expect(bySetOrder(["sfd-002", "prm-001", "ogn-010a", "gone-1", "ogn-010", "ogn-003"], info, ["OGN", "SFD"])).toEqual([
    "ogn-003", "ogn-010", "ogn-010a", "sfd-002", "prm-001", "gone-1",
  ]);
});
