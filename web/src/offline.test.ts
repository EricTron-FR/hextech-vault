import { describe, expect, it } from "vitest";
import { noteAnswer, offlineSince, warmList } from "./offline";

const answer = (headers: Record<string, string>) => new Response("{}", { headers });

describe("knowing the app shows kept data", () => {
  it("is online until an answer comes from what the phone kept", () => {
    noteAnswer(answer({}));
    expect(offlineSince()).toBe("");
  });
  it("tells since when, keeping the oldest answer shown, in the hour of the phone", () => {
    noteAnswer(answer({ "X-Offline": "1", "X-Fetched-At": new Date(2026, 11, 6, 10, 2).toISOString() }));
    noteAnswer(answer({ "X-Offline": "1", "X-Fetched-At": new Date(2026, 11, 5, 22, 4).toISOString() }));
    noteAnswer(answer({ "X-Offline": "1", "X-Fetched-At": new Date(2026, 11, 6, 9, 0).toISOString() }));
    expect(offlineSince()).toBe("2026-12-05T22:04");
  });
  it("is online again at the first answer of the Raspberry", () => {
    noteAnswer(answer({}));
    expect(offlineSince()).toBe("");
  });
});

describe("the pictures kept for later", () => {
  it("are the thumbnails, those of the owned cards first, each once", () => {
    const card = (thumb: string, own: number) => ({ thumb, finishes: [{ own: own ? { EN: own } : {} }] });
    expect(warmList([card("/images/thumb/a.webp", 0), card("/images/thumb/b.webp", 2), card("", 1), card("/images/thumb/b.webp", 0)] as never)).toEqual(["/images/thumb/b.webp", "/images/thumb/a.webp"]);
  });
});
