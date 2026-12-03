// Plan 378: 节点 edit dialog 「价格」 ↔ cents (the panel stores whole cents).

const MAX_CENTS = 100_000_000; // 1,000,000.00 (same cap as the panel)

/** "800" → 80000, "39.9" → 3990, "¥1,200" → 120000, "" → 0, bad → null. */
export function priceTextToCents(text: string): number | null {
  const t = text.trim().replace(/[¥$￥,，\s]/g, "");

  if (t === "") return 0;
  if (!/^\d{1,7}(\.\d{1,2})?$/.test(t)) return null;
  const [whole, frac = ""] = t.split(".");
  const cents = Number(whole) * 100 + Number((frac + "00").slice(0, 2));

  return cents > MAX_CENTS ? null : cents;
}

/** 80000 → "800", 3990 → "39.9", 1234 → "12.34". */
export function centsToPriceText(cents: number): string {
  const whole = Math.floor(cents / 100);
  const frac = cents % 100;

  if (frac === 0) return String(whole);

  return frac % 10 === 0
    ? `${whole}.${frac / 10}`
    : `${whole}.${String(frac).padStart(2, "0")}`;
}
