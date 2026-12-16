export function formatMoney(
  value: number | undefined,
  currency = "USD",
  locale = "en-US",
) {
  return new Intl.NumberFormat(locale === "zh-CN" ? "zh-CN" : "en-US", {
    style: "currency",
    currency,
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(value ?? 0);
}

export function MoneyDisplay({
  value,
  currency = "USD",
  locale = "en-US",
}: {
  value?: number;
  currency?: string;
  locale?: string;
}) {
  return <span className="mono">{formatMoney(value, currency, locale)}</span>;
}
