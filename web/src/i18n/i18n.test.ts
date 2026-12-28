import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { en } from "./en";
import { type Key, tr } from "./tr";

const holes = (text: string) => (text.match(/\{\w+\}/g) ?? []).sort();
const src = join(process.cwd(), "src");
const sources = readdirSync(src, { recursive: true, encoding: "utf8" })
  .filter((name) => name.endsWith(".tsx") && !name.endsWith(".test.tsx"))
  .map((name) => [name, readFileSync(join(src, name), "utf8")] as const);

describe("texts", () => {
  it("has the same keys and values to fill in in both languages", () => {
    expect(Object.keys(en).sort()).toEqual(Object.keys(tr).sort());
    for (const key of Object.keys(tr) as Key[]) {
      expect(tr[key].trim(), key).not.toBe("");
      expect(en[key].trim(), key).not.toBe("");
      expect(holes(en[key]), key).toEqual(holes(tr[key]));
    }
  });

  it("uses every key", () => {
    const all = [...sources.map(([, text]) => text)].join("\n");
    // Keys that are put together, such as `state.${state}`.
    const prefixes = [...all.matchAll(/`([\w.]+\.)\$\{/g)].map((m) => m[1] ?? "");
    const unused = Object.keys(tr).filter((key) => !all.includes(`"${key}"`) && !prefixes.some((p) => key.startsWith(p)));
    expect(unused).toEqual([]);
  });

  it("has no text outside the translations", () => {
    const found: string[] = [];
    for (const [name, text] of sources) {
      // Names that are the same in every language are marked with translate="no".
      const code = text.replace(/<(\w+)[^>]*translate="no"[^>]*>[^<]*<\/\1>/g, "");
      // Text between tags; code between ">" and "<" has one of these signs.
      for (const m of code.matchAll(/(?<!=)>(?!,)([^<>{}()=;$`]*\p{L}{2,}[^<>{}()=;$`]*)(?=<\/|<[a-z]|\{)/gu)) found.push(`${name}: ${m[1]}`);
      for (const m of code.matchAll(/\s(?:title|label|placeholder|aria-label|alt)="([^"]+)"/g)) found.push(`${name}: ${m[1]}`);
    }
    expect(found).toEqual([]);
  });
});
