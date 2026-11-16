/**
 * Strips punctuation from a CPF (11 digits) or CNPJ (14 digits) and validates its check digits.
 * Returns the digits, or null when invalid. Mirrors pkg/billing.NormalizeTaxID on the backend.
 */
export function normalizeTaxId(input: string): string | null {
  if (/[^\d.\-/\s]/.test(input)) {
    return null;
  }
  const digits = input.replace(/\D/g, "");
  if (digits.length !== 11 && digits.length !== 14) {
    return null;
  }
  if (/^(\d)\1+$/.test(digits)) {
    return null;
  }
  const d = digits.split("").map(Number);
  const valid = digits.length === 11 ? validCPF(d) : validCNPJ(d);
  return valid ? digits : null;
}

function validCPF(d: number[]): boolean {
  const check = (n: number) => {
    let sum = 0;
    for (let i = 0; i < n; i++) {
      sum += d[i] * (n + 1 - i);
    }
    const r = (sum * 10) % 11;
    return r === 10 ? 0 : r;
  };
  return check(9) === d[9] && check(10) === d[10];
}

function validCNPJ(d: number[]): boolean {
  const w1 = [5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2];
  const w2 = [6, 5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2];
  const check = (w: number[]) => {
    const sum = w.reduce((acc, weight, i) => acc + d[i] * weight, 0);
    const r = sum % 11;
    return r < 2 ? 0 : 11 - r;
  };
  return check(w1) === d[12] && check(w2) === d[13];
}
