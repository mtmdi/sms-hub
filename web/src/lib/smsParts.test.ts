import { it, expect } from "vitest";
import { smsParts, renderSample } from "./smsParts";
it.each([
  ["", "GSM-7", 0, 0],
  ["a".repeat(160), "GSM-7", 1, 0],
  ["a".repeat(161), "GSM-7", 2, 145],
  ["^".repeat(80), "GSM-7", 1, 0],
  ["^".repeat(81), "GSM-7", 2, 143],
  ["a".repeat(152) + "€" + "b".repeat(7), "GSM-7", 2, 144],
  ["ی".repeat(70), "UCS-2", 1, 0],
  ["ی".repeat(71), "UCS-2", 2, 63],
  ["🙂".repeat(36), "UCS-2", 2, 61],
  ["a".repeat(66) + "🙂" + "abc", "UCS-2", 2, 62],
  ["a".repeat(70) + "\u200c", "UCS-2", 2, 63],
  ["’", "UCS-2", 1, 69],
  ["\f^{}\\[~]|€", "GSM-7", 1, 140],
  ["@£$¥èéùìòÇ\nØø\rÅå", "GSM-7", 1, 144],
] as const)(
  "segments %#",
  (text, encoding, partCount, remainingInCurrentPart) => {
    expect(smsParts(text)).toMatchObject({
      encoding,
      partCount,
      remainingInCurrentPart,
      charCount: [...text].length,
      zwnj: text.includes("\u200c"),
    });
  },
);
it("counts rendered fields, URL and opt-out", () => {
  const result = renderSample(
    "{{first_name|x}} {{custom.x|fallback}} {{short_link}}",
    "s.example",
  );
  expect(result).toBe("سارا fallback https://s.example/aB3x9K\nلغو11");
  expect(smsParts(result).encoding).toBe("UCS-2");
});
