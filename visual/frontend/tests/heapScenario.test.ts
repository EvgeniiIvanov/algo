// Тест шва фронта (docs/SPEC.md): разбор входа min-кучи, построение URL
// маршрута /api/run/heap и зеркальная валидация значений и лимита
// (зеркало visual/server/heap.go). Сервер перепроверяет — он авторитетен.
import { describe, expect, it } from "vitest";
import {
  HEAP_VALUE_MAX,
  HEAP_VALUE_MIN,
  MAX_HEAP_ITEMS,
  parseHeapItems,
} from "../src/heap";
import { buildHeapRunURL } from "../src/sse";

describe("parseHeapItems", () => {
  it("разбирает пары «priority value» по одной на строку", () => {
    expect(parseHeapItems("5 1\n3 2\n8 3")).toEqual([
      { priority: 5, value: 1 },
      { priority: 3, value: 2 },
      { priority: 8, value: 3 },
    ]);
  });

  it("пустые строки игнорирует, пустой ввод — пустой сценарий", () => {
    expect(parseHeapItems("\n  5 1  \n\n\t3 2\n")).toEqual([
      { priority: 5, value: 1 },
      { priority: 3, value: 2 },
    ]);
    expect(parseHeapItems("")).toEqual([]);
    expect(parseHeapItems("  \n\n ")).toEqual([]);
  });

  it("принимает отрицательные значения и границы диапазона", () => {
    expect(parseHeapItems("-5 -7")).toEqual([{ priority: -5, value: -7 }]);
    expect(parseHeapItems(`${HEAP_VALUE_MIN} ${HEAP_VALUE_MAX}`)).toEqual([
      { priority: HEAP_VALUE_MIN, value: HEAP_VALUE_MAX },
    ]);
  });

  it("отвергает неверное число полей", () => {
    expect(() => parseHeapItems("1")).toThrow("ровно два числа «priority value»");
    expect(() => parseHeapItems("1 2 3")).toThrow("ровно два числа «priority value»");
  });

  it("отвергает нецелые и мусор в обоих полях", () => {
    expect(() => parseHeapItems("x 2")).toThrow("не удалось разобрать «x»");
    expect(() => parseHeapItems("1 x")).toThrow("не удалось разобрать «x»");
    expect(() => parseHeapItems("1.5 2")).toThrow("не удалось разобрать «1.5»");
    expect(() => parseHeapItems("1 2.5")).toThrow("не удалось разобрать «2.5»");
  });

  it("отвергает значения за границами диапазона обоих полей", () => {
    expect(() => parseHeapItems(`${HEAP_VALUE_MIN - 1} 0`)).toThrow(
      `priority ${HEAP_VALUE_MIN - 1} вне диапазона`,
    );
    expect(() => parseHeapItems(`${HEAP_VALUE_MAX + 1} 0`)).toThrow(
      `priority ${HEAP_VALUE_MAX + 1} вне диапазона`,
    );
    expect(() => parseHeapItems(`0 ${HEAP_VALUE_MIN - 1}`)).toThrow(
      `value ${HEAP_VALUE_MIN - 1} вне диапазона`,
    );
    expect(() => parseHeapItems(`0 ${HEAP_VALUE_MAX + 1}`)).toThrow(
      `value ${HEAP_VALUE_MAX + 1} вне диапазона`,
    );
  });

  it("применяет лимит 20 элементов", () => {
    expect(MAX_HEAP_ITEMS).toBe(20);
    const twenty = Array.from({ length: 20 }, (_, i) => `${i} ${i}`).join("\n");
    expect(parseHeapItems(twenty)).toHaveLength(20);
    expect(() => parseHeapItems(`${twenty}\n20 20`)).toThrow("не более 20 элементов");
  });
});

describe("buildHeapRunURL", () => {
  it("строит URL маршрута /api/run/heap с закодированными парами", () => {
    const items = parseHeapItems("5 1\n3 2");
    expect(buildHeapRunURL(items)).toBe("/api/run/heap?items=5+1%0A3+2");
  });

  it("пустой сценарий уезжает пустым параметром items", () => {
    expect(buildHeapRunURL(parseHeapItems(""))).toBe("/api/run/heap?items=");
  });

  it("отрицательные значения кодируются как есть", () => {
    expect(buildHeapRunURL(parseHeapItems("-5 -7"))).toBe(
      "/api/run/heap?items=-5+-7",
    );
  });
});
