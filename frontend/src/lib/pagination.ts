type QueryValue = string | string[] | undefined;

export type ListSearchParams = Promise<Record<string, QueryValue>>;

export function firstValue(value: QueryValue): string {
  return (Array.isArray(value) ? value[0] : value) ?? "";
}

export function pageNumber(value: QueryValue): number {
  const raw = firstValue(value);
  const page = Number(raw);
  return /^[1-9]\d*$/.test(raw) && page <= 2147483647 ? page : 1;
}
