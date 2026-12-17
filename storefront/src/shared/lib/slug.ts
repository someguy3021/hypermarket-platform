// RU→Latin transliteration for human-readable product URLs.
// /product/<slug>-<uuid> — the page resolves the uuid from the tail, and
// bare uuid links keep working (length-36 params).

const RU_MAP: Record<string, string> = {
  а: "a", б: "b", в: "v", г: "g", д: "d", е: "e", ё: "e", ж: "zh",
  з: "z", и: "i", й: "y", к: "k", л: "l", м: "m", н: "n", о: "o",
  п: "p", р: "r", с: "s", т: "t", у: "u", ф: "f", х: "h", ц: "c",
  ч: "ch", ш: "sh", щ: "sch", ъ: "", ы: "y", ь: "", э: "e", ю: "yu",
  я: "ya",
};

export function makeSlug(title: string): string {
  const latin = title
    .toLowerCase()
    .split("")
    .map((ch) => RU_MAP[ch] ?? ch)
    .join("");
  const slug = latin.replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "");
  // Keep URLs reasonable: cut at a word boundary under 60 chars.
  if (slug.length <= 60) {
    return slug;
  }
  const cut = slug.slice(0, 60);
  return cut.slice(0, cut.lastIndexOf("-") > 0 ? cut.lastIndexOf("-") : 60);
}

/** Extract the product uuid from a param that may be "<slug>-<uuid>". */
export function productIdFromParam(param: string): string {
  return param.length > 36 ? param.slice(-36) : param;
}

export function productHref(id: string, title: string): string {
  return `/product/${makeSlug(title)}-${id}`;
}
