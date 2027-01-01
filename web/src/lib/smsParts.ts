const basic = new Set(
  "@" +
    "£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞÆæßÉ !\"#¤%&'()*+,-./0123456789:;<=>?¡ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÑÜ§¿abcdefghijklmnopqrstuvwxyzäöñüà",
);
const ext = new Set("\f^{}\\[~]|€");
export function smsParts(text: string) {
  const chars = Array.from(text);
  const trigger = chars.find((c) => !basic.has(c) && !ext.has(c));
  const units = chars.map((c) => (trigger ? c.length : ext.has(c) ? 2 : 1));
  const renderedLength = units.reduce<number>((a, b) => a + b, 0);
  const single = trigger ? 70 : 160,
    capacity = renderedLength <= single ? single : trigger ? 67 : 153;
  let used = 0,
    partCount = text ? 1 : 0;
  for (const n of units) {
    if (used + n > capacity) {
      partCount++;
      used = 0;
    }
    used += n;
  }
  return {
    encoding: trigger ? "UCS-2" : "GSM-7",
    charCount: chars.length,
    renderedLength,
    partCount,
    capacity,
    remainingInCurrentPart: text ? capacity - used : 0,
    trigger,
    zwnj: text.includes("\u200c"),
  };
}
export function renderSample(text: string, host: string, suffix = "\nلغو11") {
  const fields: Record<string, string> = {
    first_name: "سارا",
    last_name: "کریمی",
    city: "تهران",
    short_link: host ? "https://" + host + "/aB3x9K" : "",
  };
  return (
    text.replace(
      /\{\{([^{}|]+)(?:\|([^{}]*))?\}\}/g,
      (_, key: string, fallback: string) =>
        Object.hasOwn(fields, key.trim())
          ? fields[key.trim()]
          : (fallback ?? ""),
    ) + suffix
  );
}
