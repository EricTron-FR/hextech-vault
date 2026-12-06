import { expect, test } from "vitest";
import { keyBytes } from "./push";

test("the server key, in URL-safe base64 without padding, becomes bytes", () => {
  expect([...keyBytes("AQID")]).toEqual([1, 2, 3]);
  expect([...keyBytes("-_8")]).toEqual([251, 255]);
  expect([...keyBytes("AQ")]).toEqual([1]);
});
