import { useState } from "react";
import { type Language, languages, useI18n } from "./i18n";

export function LanguageChoice() {
  const { language, setLanguage, t } = useI18n();
  return (
    <label className="choice">
      <span>{t("settings.language")}</span>
      <select className="field" value={language} onChange={(event) => setLanguage(event.target.value as Language)}>
        {Object.entries(languages).map(([value, name]) => (
          <option key={value} value={value} lang={value}>
            {name}
          </option>
        ))}
      </select>
    </label>
  );
}

const themes = ["system", "light", "dark"] as const;
type Theme = (typeof themes)[number];

const savedTheme = (): Theme => themes.find((theme) => theme === localStorage.getItem("theme")) ?? "system";

/** Called before the first paint, so that the page does not flash. */
export function applyTheme(theme: Theme = savedTheme()) {
  if (theme === "system") delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = theme;
}

export function ThemeChoice() {
  const { t } = useI18n();
  const [theme, setTheme] = useState(savedTheme);
  return (
    <label className="choice">
      <span>{t("settings.theme")}</span>
      <select
        className="field"
        value={theme}
        onChange={(event) => {
          const next = event.target.value as Theme;
          localStorage.setItem("theme", next);
          applyTheme(next);
          setTheme(next);
        }}
      >
        {themes.map((value) => (
          <option key={value} value={value}>
            {t(`settings.theme.${value}`)}
          </option>
        ))}
      </select>
    </label>
  );
}
