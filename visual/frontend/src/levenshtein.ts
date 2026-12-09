// Парсинг входа Левенштейна на клиенте (зеркало
// visual/server/levenshtein.go): ловим ошибки ввода до Run; сервер
// перепроверяет — он авторитетен.
//
// Вход: обязательные source и target; пустая строка валидна. Каждая строка
// — валидная последовательность Unicode scalar values без одиночных UTF-16
// surrogate и не более 20 rune. JS-строки хранятся в UTF-16, поэтому
// «невалидный UTF-8» на фронте проявляется ровно как одиночная surrogate;
// лимит считается по code points (Unicode rune), а не по code units.

/** Предел визуального Run на каждую строку (в rune). */
export const MAX_LEVENSHTEIN_RUNES = 20;

/** Поля формы Левенштейна — сырые строки ввода. */
export interface LevenshteinFormFields {
  source: string;
  target: string;
}

/** Разобранный и валидированный вход Левенштейна. */
export interface LevenshteinScenario {
  source: string;
  target: string;
}

/**
 * Проверить одну строку: отсутствие одиночных UTF-16 surrogate (не
 * Unicode scalar values) и не более 20 rune. Возвращает исходную строку.
 */
export function validateLevenshteinText(raw: string, field: string): string {
  let runes = 0;
  for (let i = 0; i < raw.length; i++) {
    const code = raw.charCodeAt(i);
    if (code >= 0xd800 && code <= 0xdbff) {
      const next = raw.charCodeAt(i + 1);
      if (!(next >= 0xdc00 && next <= 0xdfff)) {
        throw new Error(
          `параметр ${field} содержит одиночную UTF-16 surrogate: допустимы только Unicode scalar values`,
        );
      }
      i++; // суррогатная пара — одна rune
      runes++;
      continue;
    }
    if (code >= 0xdc00 && code <= 0xdfff) {
      throw new Error(
        `параметр ${field} содержит одиночную UTF-16 surrogate: допустимы только Unicode scalar values`,
      );
    }
    runes++;
  }
  if (runes > MAX_LEVENSHTEIN_RUNES) {
    throw new Error(
      `параметр ${field} содержит ${runes} rune: визуальный Run принимает не более ${MAX_LEVENSHTEIN_RUNES} rune на строку`,
    );
  }
  return raw;
}

/**
 * Разобрать весь вход Левенштейна (зеркало parseLevenshteinInput сервера):
 * source и target обязательны, пустые строки валидны.
 */
export function parseLevenshteinScenario(fields: LevenshteinFormFields): LevenshteinScenario {
  return {
    source: validateLevenshteinText(fields.source, "source"),
    target: validateLevenshteinText(fields.target, "target"),
  };
}
