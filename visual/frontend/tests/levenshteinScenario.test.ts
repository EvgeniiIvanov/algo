// Тест шва фронта (docs/SPEC.md): разбор входа Левенштейна, построение URL
// маршрута /api/run/levenshtein и зеркальная валидация Unicode rune и лимита
// (зеркало visual/server/levenshtein.go). Сервер перепроверяет — он
// авторитетен.
import { describe, expect, it } from "vitest";
import {
  MAX_LEVENSHTEIN_RUNES,
  parseLevenshteinScenario,
  validateLevenshteinText,
  type LevenshteinFormFields,
} from "../src/levenshtein";
import { buildLevenshteinRunURL } from "../src/sse";

/** Валидные поля формы по умолчанию; переопределения — вторым аргументом. */
function fields(overrides: Partial<LevenshteinFormFields> = {}): LevenshteinFormFields {
  return { source: "kitten", target: "sitting", ...overrides };
}

describe("validateLevenshteinText", () => {
  it("принимает пустую строку и ровно 20 rune", () => {
    expect(validateLevenshteinText("", "source")).toBe("");
    expect(MAX_LEVENSHTEIN_RUNES).toBe(20);
    expect(validateLevenshteinText("a".repeat(20), "source")).toHaveLength(20);
  });

  it("считает лимит по Unicode rune, а не по UTF-16 code units", () => {
    // 20 supplementary rune — 40 code units, но 20 rune: граница принимается.
    expect(validateLevenshteinText("😀".repeat(20), "target")).toBe("😀".repeat(20));
    expect(() => validateLevenshteinText("😀".repeat(21), "target")).toThrow(
      "содержит 21 rune",
    );
    expect(() => validateLevenshteinText("a".repeat(21), "source")).toThrow(
      "не более 20 rune",
    );
  });

  it("отвергает одиночные UTF-16 surrogate", () => {
    expect(() => validateLevenshteinText("\uD800", "source")).toThrow(
      "одиночную UTF-16 surrogate",
    );
    expect(() => validateLevenshteinText("a\uD800b", "source")).toThrow(
      "одиночную UTF-16 surrogate",
    );
    expect(() => validateLevenshteinText("\uDC00", "target")).toThrow(
      "одиночную UTF-16 surrogate",
    );
    expect(() => validateLevenshteinText("a\uDC00", "target")).toThrow(
      "одиночную UTF-16 surrogate",
    );
  });

  it("принимает корректную суррогатную пару как одну rune", () => {
    expect(validateLevenshteinText("😀", "source")).toBe("😀");
  });
});

describe("parseLevenshteinScenario", () => {
  it("разбирает валидный вход целиком и сохраняет пустые строки", () => {
    expect(parseLevenshteinScenario(fields())).toEqual({
      source: "kitten",
      target: "sitting",
    });
    expect(parseLevenshteinScenario(fields({ source: "", target: "" }))).toEqual({
      source: "",
      target: "",
    });
    expect(parseLevenshteinScenario(fields({ source: "", target: "abc" }))).toEqual({
      source: "",
      target: "abc",
    });
  });

  it("проверяет оба поля", () => {
    expect(() => parseLevenshteinScenario(fields({ source: "a".repeat(21) }))).toThrow(
      "параметр source",
    );
    expect(() => parseLevenshteinScenario(fields({ target: "\uD800" }))).toThrow(
      "параметр target",
    );
  });
});

describe("buildLevenshteinRunURL", () => {
  it("строит URL маршрута /api/run/levenshtein с обоими параметрами", () => {
    expect(buildLevenshteinRunURL(parseLevenshteinScenario(fields()))).toBe(
      "/api/run/levenshtein?source=kitten&target=sitting",
    );
  });

  it("пустые строки уезжают пустыми параметрами", () => {
    expect(
      buildLevenshteinRunURL(parseLevenshteinScenario(fields({ source: "", target: "" }))),
    ).toBe("/api/run/levenshtein?source=&target=");
  });

  it("кодирует Unicode и пробелы", () => {
    expect(
      buildLevenshteinRunURL(parseLevenshteinScenario(fields({ source: "😀 a", target: "кот" }))),
    ).toBe(
      "/api/run/levenshtein?source=%F0%9F%98%80+a&target=%D0%BA%D0%BE%D1%82",
    );
  });
});
