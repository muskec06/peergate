import { createContext, type ReactNode, useContext, useEffect, useMemo, useState } from "react";
import { en } from "./en";
import { type Key, tr } from "./tr";

export type { Key };
export type Language = "tr" | "en";
const texts: Record<Language, Record<Key, string>> = { tr, en };
export const languages: Record<Language, string> = { tr: "Türkçe", en: "English" };

// The organization works in Turkey; the time zone does not follow the browser.
const timeZone = "Europe/Istanbul";

type Values = Record<string, string | number>;

function build(language: Language) {
  const locale = language === "tr" ? "tr-TR" : "en-GB";
  const dateTime = new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short", timeZone });
  const date = new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeZone });
  const relative = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
  const number = new Intl.NumberFormat(locale);
  return {
    language,
    t: (key: Key, values: Values = {}): string =>
      texts[language][key].replace(/\{(\w+)\}/g, (_, name: string) => {
        const value = values[name];
        return typeof value === "number" ? number.format(value) : (value ?? "");
      }),
    bytes: (n: number) => {
      const unit = n < 1e6 ? "kilobyte" : n < 1e9 ? "megabyte" : "gigabyte";
      const value = n / { kilobyte: 1e3, megabyte: 1e6, gigabyte: 1e9 }[unit];
      return new Intl.NumberFormat(locale, { style: "unit", unit, maximumFractionDigits: 1 }).format(value);
    },
    dateTime: (iso: string) => dateTime.format(new Date(iso)),
    date: (iso: string) => date.format(new Date(iso)),
    /** month is such as 2026-12. */
    month: (month: string) => new Intl.DateTimeFormat(locale, { month: "long", year: "numeric", timeZone: "UTC" }).format(new Date(`${month}-01T00:00:00Z`)),
    ago: (iso: string, now = Date.now()) => {
      const seconds = Math.min(0, Math.round((new Date(iso).getTime() - now) / 1000));
      if (seconds > -60) return relative.format(seconds, "second");
      if (seconds > -3600) return relative.format(Math.round(seconds / 60), "minute");
      if (seconds > -86400) return relative.format(Math.round(seconds / 3600), "hour");
      return relative.format(Math.round(seconds / 86400), "day");
    },
  };
}

export type I18n = ReturnType<typeof build> & { setLanguage: (language: Language) => void };
const Context = createContext<I18n | null>(null);

function preferred(): Language {
  const saved = localStorage.getItem("language");
  if (saved === "tr" || saved === "en") return saved;
  return navigator.language.toLowerCase().startsWith("en") ? "en" : "tr";
}

export function I18nProvider({ children }: { children: ReactNode }) {
  const [language, setLanguage] = useState(preferred);
  useEffect(() => {
    document.documentElement.lang = language;
  }, [language]);
  const value = useMemo(
    () => ({
      ...build(language),
      setLanguage: (next: Language) => {
        localStorage.setItem("language", next);
        setLanguage(next);
      },
    }),
    [language],
  );
  return <Context value={value}>{children}</Context>;
}

export function useI18n(): I18n {
  const value = useContext(Context);
  if (!value) throw new Error("no I18nProvider");
  return value;
}
