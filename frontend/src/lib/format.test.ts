import { describe, expect, it } from "vitest";
import { catalogCode, formatCompactCount, formatDuration } from "./format";

describe("formatDuration", () => {
  it.each([
    { ms: 0, want: "00:00" },
    { ms: -500, want: "00:00" },
    { ms: 9000, want: "00:09" },
    { ms: 228_000, want: "03:48" },
    { ms: 3_661_000, want: "61:01" },
  ])("formats $ms ms as $want", ({ ms, want }) => {
    expect(formatDuration(ms)).toBe(want);
  });
});

describe("formatCompactCount", () => {
  it.each([
    { n: 0, want: "0" },
    { n: 950, want: "950" },
    { n: 1000, want: "1K" },
    { n: 14_280, want: "14.3K" },
    { n: 2_500_000, want: "2.5M" },
  ])("formats $n as $want", ({ n, want }) => {
    expect(formatCompactCount(n)).toBe(want);
  });
});

describe("catalogCode", () => {
  it.each([
    { index: 0, want: "001" },
    { index: 41, want: "042" },
    { index: 999, want: "1000" },
  ])("formats index $index as $want", ({ index, want }) => {
    expect(catalogCode(index)).toBe(want);
  });
});
