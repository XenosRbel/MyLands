import { describe, expect, it } from "vitest";
import { formatRemaining } from "./queue-time";

describe("formatRemaining", () => {
  it("formats minutes and hours and never goes below zero", () => {
    expect(formatRemaining(185_000)).toBe("3:05");
    expect(formatRemaining(3_723_000)).toBe("1:02:03");
    expect(formatRemaining(900)).toBe("0:01");
    expect(formatRemaining(-5)).toBe("0:00");
  });
});
