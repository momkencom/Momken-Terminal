export type MarketingSearchParams = Promise<{ lang?: string }>;

export async function resolveMarketingLocale(
  searchParams: MarketingSearchParams,
): Promise<"ar" | "en"> {
  const params = await searchParams;
  return params.lang === "en" ? "en" : "ar";
}
