import { bootstrapCopy } from "./bootstrapcopy_gen";
import type { MessageKey } from "./en";
import type { Locale } from "./locale";

// `Locale` is written in ./locale, which must load without the catalogs. The
// annotation fails the build when a locale is added to only one of the two.
export const catalogs: Record<Locale, Partial<Record<MessageKey, string>>> = {
  en: { ...bootstrapCopy },
  de: { ...bootstrapCopy },
  vi: { ...bootstrapCopy },
};

export type CatalogLevel = "essential" | "complete";
export const loadedCatalogs = new Set<Locale>();
const essentialCatalogs = new Set<Locale>();
const catalogFailures = new Map<string, unknown>();
// Marked the way React's `use()` reads a settled thenable, so a render after
// the catalog arrives reads it without suspending.
type CatalogLoad = Promise<void> & { status?: string; value?: undefined };
const catalogLoads = new Map<string, CatalogLoad>();
const catalogLoaders = {
  en: () => import("./en").then((module) => module.en),
  de: () => import("./de").then((module) => module.de),
  vi: () => import("./vi").then((module) => module.vi),
};
const essentialLoaders = {
  en: () => import("./essential/en_gen.json").then((module) => module.default),
  de: () => import("./essential/de_gen.json").then((module) => module.default),
  vi: () => import("./essential/vi_gen.json").then((module) => module.default),
};

/** The performance mark set once the complete catalog of `locale` is in place.
 *  The palette and every screen not drawn from the essential copy read it. */
export function completeCopyMark(locale: Locale): string {
  return `margince:copy:${locale}`;
}

export function localeLoaded(locale: Locale, level: CatalogLevel): boolean {
  return (
    loadedCatalogs.has(locale) ||
    (level === "essential" && essentialCatalogs.has(locale))
  );
}

function loadCatalog(locale: Locale, level: CatalogLevel): Promise<void> {
  // The complete catalog answers for the essential one as well.
  const answers = loadedCatalogs.has(locale) ? "complete" : level;
  const known = catalogLoads.get(`${locale}/${answers}`);
  if (known) return known;
  const key = `${locale}/${level}`;
  catalogFailures.delete(key);
  const loader = level === "complete" ? catalogLoaders : essentialLoaders;
  const loading: CatalogLoad = loader[locale]()
    .then((catalog) => {
      Object.assign(catalogs[locale], catalog);
      if (level === "complete") {
        loadedCatalogs.add(locale);
        // The loader also runs in jsdom test hosts, whose `performance` has no marks.
        if (typeof performance.mark === "function") {
          performance.mark(completeCopyMark(locale));
        }
      } else {
        essentialCatalogs.add(locale);
      }
      loading.status = "fulfilled";
      loading.value = undefined;
    })
    .catch((error: unknown) => {
      catalogLoads.delete(key);
      catalogFailures.set(key, error);
      throw error;
    });
  catalogLoads.set(key, loading);
  return loading;
}

/** Whether something has asked for the complete catalog of `locale`. */
export function completeRequested(locale: Locale): boolean {
  return loadedCatalogs.has(locale) || catalogLoads.has(`${locale}/complete`);
}

export function loadLocale(locale: Locale): Promise<void> {
  return loadCatalog(locale, "complete");
}

export function loadEssentialLocale(locale: Locale): Promise<void> {
  return loadCatalog(locale, "essential");
}

export function localeReady(
  locale: Locale,
  level: CatalogLevel = "complete",
): Promise<void> {
  const key = `${locale}/${level}`;
  if (catalogFailures.has(key)) throw catalogFailures.get(key);
  return loadCatalog(locale, level);
}

export function resetLocaleFailures(): void {
  catalogFailures.clear();
}
