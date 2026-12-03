// Парсинг входа min-кучи на клиенте (зеркало visual/server/heap.go):
// ловим ошибки ввода до Run; сервер перепроверяет — он авторитетен.
// Вход: items — пары «priority value» по одной на строку (пустое значение —
// пустой сценарий). Оба поля — целые в диапазоне -1_000_000..1_000_000;
// элементов — не более 20. Токенизация строк — Go-семантика whitespace
// (splitScenarioFields), потому что маршрут новый и зеркалит сервер, а не
// прежние клиентские парсеры (см. ADR-0004).
//
// Числа — грамматика Go strconv.Atoi из общего модуля decimalInteger.ts.

import { parseDecimalInteger } from "./decimalInteger";
import { splitScenarioFields } from "./scenarioFields";

/** Ограничения входа — как на сервере (visual/server/heap.go). */
export const MAX_HEAP_ITEMS = 20;
export const HEAP_VALUE_MIN = -1_000_000;
export const HEAP_VALUE_MAX = 1_000_000;

/** Одна пара ввода min-кучи: priority задаёт порядок, value — данные. */
export interface HeapItemInput {
  priority: number;
  value: number;
}

/**
 * Разобрать сценарий min-кучи: пары «priority value» по одной на строку,
 * пустые строки игнорируются, пустой ввод — пустой сценарий. Оба поля —
 * целые в диапазоне -1_000_000..1_000_000; элементов — не более 20.
 * Бросает Error с понятным сообщением (зеркало сервера).
 */
export function parseHeapItems(raw: string): HeapItemInput[] {
  const items: HeapItemInput[] = [];
  raw.split("\n").forEach((line, i) => {
    const fields = splitScenarioFields(line);
    if (fields.length === 0) return; // пустая строка — не элемент
    const lineNo = i + 1;
    if (fields.length !== 2) {
      throw new Error(
        `строка ${lineNo}: ожидается ровно два числа «priority value», получено «${fields.join(" ")}»`,
      );
    }
    const priority = parseHeapInt(fields[0], "priority", lineNo);
    const value = parseHeapInt(fields[1], "value", lineNo);
    if (priority < HEAP_VALUE_MIN || priority > HEAP_VALUE_MAX) {
      throw new Error(
        `строка ${lineNo}: priority ${priority} вне диапазона ${HEAP_VALUE_MIN}..${HEAP_VALUE_MAX}`,
      );
    }
    if (value < HEAP_VALUE_MIN || value > HEAP_VALUE_MAX) {
      throw new Error(
        `строка ${lineNo}: value ${value} вне диапазона ${HEAP_VALUE_MIN}..${HEAP_VALUE_MAX}`,
      );
    }
    if (items.length === MAX_HEAP_ITEMS) {
      throw new Error(
        `элементов больше ${MAX_HEAP_ITEMS}: первая лишняя пара — на строке ${lineNo}; разрешено не более ${MAX_HEAP_ITEMS} элементов`,
      );
    }
    items.push({ priority, value });
  });
  return items;
}

/** Общий разбор целого поля строки с сообщением в духе сервера. */
function parseHeapInt(raw: string, field: string, lineNo: number): number {
  const result = parseDecimalInteger(raw);
  if (!result.ok) {
    if (result.reason === "syntax") {
      throw new Error(
        `строка ${lineNo}: не удалось разобрать «${result.input}» как целое число: ${field} — одно целое число`,
      );
    }
    throw new Error(
      `строка ${lineNo}: значение ${field} за пределами точного диапазона JavaScript: поддерживаются целые от -${Number.MAX_SAFE_INTEGER} до ${Number.MAX_SAFE_INTEGER}`,
    );
  }
  return result.value;
}
