import { useState } from "react";

export const V2_CURRENCIES = ["USD", "CNY", "EUR", "JPY", "GBP"] as const;
export type V2Currency = (typeof V2_CURRENCIES)[number];
const KEY = "liteaig.currency";

function valid(value: string | null): value is V2Currency {
  return value !== null && (V2_CURRENCIES as readonly string[]).includes(value);
}

export function useCurrency(defaultCode: V2Currency = "USD") {
  const [currency, setCurrencyState] = useState<V2Currency>(() => {
    if (typeof window === "undefined") return defaultCode;
    const stored = window.localStorage.getItem(KEY);
    return valid(stored) ? stored : defaultCode;
  });
  const setCurrency = (value: V2Currency) => {
    setCurrencyState(value);
    if (typeof window !== "undefined") window.localStorage.setItem(KEY, value);
  };
  return [currency, setCurrency] as const;
}
