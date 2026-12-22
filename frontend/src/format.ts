const currency = new Intl.NumberFormat("en-US", { style: "currency", currency: "USD" });

export const money = (cents: number) => currency.format(cents / 100);

export const dateTime = (iso: string) =>
  new Date(iso).toLocaleString("en-US", { dateStyle: "medium", timeStyle: "short" });

export const toCents = (dollars: string) => Math.round(Number(dollars) * 100);

export const message = (err: unknown) => (err instanceof Error ? err.message : String(err));
