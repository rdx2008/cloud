/** Formats integer cents as Brazilian reais ("R$ 1.234,56"). */
export function formatBRL(cents: number): string {
  const negative = cents < 0;
  const abs = Math.abs(Math.trunc(cents));
  const reais = Math.floor(abs / 100)
    .toString()
    .replace(/\B(?=(\d{3})+(?!\d))/g, ".");
  const rest = (abs % 100).toString().padStart(2, "0");
  return `${negative ? "-" : ""}R$ ${reais},${rest}`;
}

/** Parses what a person types in a reais field ("19,90" or "19.90") into integer cents. NaN when invalid. */
export function parseReaisToCents(input: string): number {
  const cleaned = input.trim().replace(/\s/g, "");
  if (!/^\d+([.,]\d{1,2})?$/.test(cleaned)) {
    return NaN;
  }
  const [whole, fraction = ""] = cleaned.replace(",", ".").split(".");
  return parseInt(whole, 10) * 100 + parseInt(fraction.padEnd(2, "0"), 10);
}

/** Formats integer cents for a reais input field ("19,90"). */
export function centsToReaisInput(cents: number): string {
  return (cents / 100).toFixed(2).replace(".", ",");
}
