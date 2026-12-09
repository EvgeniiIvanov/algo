// Парсер SSE-кадров от бэкенда (visual/server/server.go, ADR-0003).
// Один вход — сырая порция из fetch-stream с одним или несколькими
// `data: {...}\n\n` событиями. Один выход — структура Frame.
//
// Шов не опускается ниже: нас не интересует, как fetch читает поток,
// нас интересует только парсинг одной порции данных.
// См. tests/sse.test.ts.

import type { GraphScenario } from "./graph";
import type { HeapItemInput } from "./heap";
import type { DijkstraScenario } from "./dijkstra";
import type { LevenshteinScenario } from "./levenshtein";
import type { Frame } from "./types";

/** Один кадр из SSE-порции. Бросает Error, если данных нет или JSON кривой. */
export function parseFrame(chunk: string): Frame {
  // Нас интересует только тело `data:`. Прочие строки (event:, id:, retry:,
  // комментарии `:`) игнорируем — бэкенд их не шлёт.
  const lines = chunk.split(/\r?\n/);
  const dataLines: string[] = [];
  for (const line of lines) {
    if (line.startsWith("data:")) {
      // После "data:" — один пробел (RFC), остальное — тело события.
      dataLines.push(line.slice("data:".length).replace(/^ /, ""));
    }
  }
  if (dataLines.length === 0) {
    throw new Error("SSE-порция не содержит события data");
  }
  const payload = dataLines.join("\n");
  let raw: unknown;
  try {
    raw = JSON.parse(payload);
  } catch (err) {
    throw new Error(`кадр не разбирается как JSON: ${(err as Error).message}`, { cause: err });
  }
  return validateFrame(raw);
}

function validateFrame(value: unknown): Frame {
  if (value === null || typeof value !== "object") {
    throw new Error("кадр не объект");
  }
  const obj = value as Record<string, unknown>;
  if (typeof obj.step !== "number" || !Number.isInteger(obj.step) || obj.step < 1) {
    throw new Error("обязательное поле step должно быть положительным целым");
  }
  if (typeof obj.kind !== "string") {
    throw new Error("обязательное поле kind должно быть строкой");
  }
  if (typeof obj.explanation !== "string") {
    throw new Error("обязательное поле explanation должно быть строкой");
  }
  if (obj.data === null || typeof obj.data !== "object") {
    throw new Error("обязательное поле data должно быть объектом");
  }
  return obj as unknown as Frame;
}

/**
 * Общий хвост всех URL-билдеров Run: маршрут под /api/run + строка запроса.
 * Кодирование параметров у всех маршрутов одинаковое — URLSearchParams.
 */
function runURL(route: string, params: URLSearchParams): string {
  return `/api/run/${route}?${params.toString()}`;
}

/**
 * Построить URL запроса Run для бэкенда.
 * Вынесено из main.ts, чтобы было что тестировать и переиспользовать.
 */
export function buildRunURL(algorithm: string, values: number[], target: number): string {
  const params = new URLSearchParams({
    values: values.join(","),
    target: String(target),
  });
  return runURL(algorithm, params);
}

/**
 * Построить URL запуска Run стека: ёмкость + сырой текст сценария.
 * Сценарий едет как есть — парсинг и валидация авторитетны на сервере.
 */
export function buildStackRunURL(capacity: number, script: string): string {
  const params = new URLSearchParams({
    capacity: String(capacity),
    script,
  });
  return runURL("stack", params);
}

/**
 * Построить URL запуска Run очереди: ёмкость + сырой текст сценария.
 * Сценарий едет как есть — парсинг и валидация авторитетны на сервере.
 */
export function buildQueueRunURL(capacity: number, script: string): string {
  const params = new URLSearchParams({
    capacity: String(capacity),
    script,
  });
  return runURL("queue", params);
}

/**
 * Построить URL запуска Run списка: сырой текст сценария. Список растущий
 * без заданной ёмкости, поэтому параметра capacity нет.
 * Сценарий едет как есть — парсинг и валидация авторитетны на сервере.
 */
export function buildListRunURL(script: string): string {
  const params = new URLSearchParams({ script });
  return runURL("list", params);
}

/**
 * Построить URL запуска Run односвязного списка: сырой текст сценария.
 * Ёмкости нет — список на указателях растёт без заданной ёмкости.
 * Сценарий едет как есть — парсинг и валидация авторитетны на сервере.
 */
export function buildLinkedListRunURL(script: string): string {
  const params = new URLSearchParams({ script });
  return runURL("linked-list", params);
}

/**
 * Построить URL запуска Run хеш-таблицы: число корзин + сырой текст
 * сценария. Сценарий едет как есть — парсинг и валидация авторитетны
 * на сервере.
 */
export function buildHashTableRunURL(buckets: number, script: string): string {
  const params = new URLSearchParams({
    buckets: String(buckets),
    script,
  });
  return runURL("hash-table", params);
}

/** Канонический список маршрутов сортировок визуального Run: единый источник имён
 * для URL-билдера ниже и для выбора алгоритма в main.ts (ALGORITHMS,
 * блок ввода, диспетчер Run). Общий вход `values`, различается только путь. */
export const SORT_ALGORITHMS = [
  "bubble-sort",
  "selection-sort",
  "insertion-sort",
  "merge-sort",
  "quick-sort",
] as const;

/** Маршрут сортировки — элемент канонического списка. */
export type SortAlgorithm = (typeof SORT_ALGORITHMS)[number];

/** Страж типа: выбран ли маршрут сортировки. */
export function isSortAlgorithm(value: string): value is SortAlgorithm {
  return (SORT_ALGORITHMS as readonly string[]).includes(value);
}

/**
 * Построить URL запуска Run сортировки (bubble, selection, insertion,
 * merge или quick): массив целых чисел через
 * запятую на маршруте выбранной сортировки. Пустой массив едет как есть —
 * сервер авторитетен и считает его валидным.
 */
export function buildSortRunURL(algorithm: SortAlgorithm, values: number[]): string {
  const params = new URLSearchParams({ values: values.join(",") });
  return runURL(algorithm, params);
}

/**
 * Построить URL запуска Run обхода бинарного дерева: вложенный JSON дерева
 * и порядок обхода. JSON едет как есть — парсинг и валидация авторитетны
 * на сервере.
 */
export function buildTreeTraversalRunURL(tree: string, order: string): string {
  const params = new URLSearchParams({ tree, order });
  return runURL("tree-traversal", params);
}

/**
 * Построить URL запуска Run сценария BST: сырой текст сценария (по одной
 * команде insert N, search N или delete N на строку). Сценарий едет как
 * есть — парсинг и валидация авторитетны на сервере.
 */
export function buildBSTRunURL(script: string): string {
  const params = new URLSearchParams({ script });
  return runURL("bst", params);
}

/**
 * Построить URL запуска Run сценария Trie: сырой текст сценария (по одной
 * команде insert W, search W, prefix W или delete W на строку). Сценарий
 * едет как есть — парсинг и валидация авторитетны на сервере. Сценарий уже
 * проверен на фронте до сериализации: одиночная UTF-16 surrogate отклонена
 * явно, потому что encodeURIComponent бросает URIError на одиночную
 * surrogate, а URLSearchParams может молча заменить её на U+FFFD.
 */
export function buildTrieRunURL(script: string): string {
  const params = new URLSearchParams({ script });
  return runURL("trie", params);
}

/**
 * Построить URL запуска Run графа: число вершин, рёбра парами «u v» по
 * одной на строку (URLSearchParams кодирует перевод строки), режим графа
 * и start/target по режиму. Сценарий уже разобран и валидирован на фронте
 * (graph.ts) — здесь только сериализация: start уходит для dfs/bfs,
 * target — только для bfs.
 */
export function buildGraphRunURL(scenario: GraphScenario): string {
  const params = new URLSearchParams({
    vertices: String(scenario.vertices),
    edges: scenario.edges.map((e) => `${e.u} ${e.v}`).join("\n"),
    directed: String(scenario.directed),
    mode: scenario.mode,
  });
  if (scenario.start !== null) {
    params.set("start", String(scenario.start));
  }
  if (scenario.target !== null) {
    params.set("target", String(scenario.target));
  }
  return runURL("graph", params);
}

/**
 * Построить URL запуска Run min-кучи: пары «priority value» по одной на
 * строку (URLSearchParams кодирует перевод строки). Сценарий уже разобран
 * и валидирован на фронте (heap.ts); здесь только сериализация. Пустой
 * сценарий уезжает пустым параметром items.
 */
export function buildHeapRunURL(items: HeapItemInput[]): string {
  const params = new URLSearchParams({
    items: items.map((item) => `${item.priority} ${item.value}`).join("\n"),
  });
  return runURL("heap", params);
}

/**
 * Построить URL запуска Run Дейкстры: число вершин, рёбра тройками
 * «u v weight» по одной на строку (URLSearchParams кодирует перевод
 * строки), режим графа, старт и необязательная цель. Сценарий уже разобран
 * и валидирован на фронте (dijkstra.ts); здесь только сериализация.
 */
export function buildDijkstraRunURL(scenario: DijkstraScenario): string {
  const params = new URLSearchParams({
    vertices: String(scenario.vertices),
    edges: scenario.edges.map((e) => `${e.u} ${e.v} ${e.weight}`).join("\n"),
    directed: String(scenario.directed),
    start: String(scenario.start),
  });
  if (scenario.target !== null) {
    params.set("target", String(scenario.target));
  }
  return runURL("dijkstra", params);
}

/**
 * Построить URL запуска Run Левенштейна: source и target — строки как есть
 * (URLSearchParams кодирует Unicode). Оба параметра присутствуют всегда —
 * пустая строка валидна и уезжает пустым значением. Вход уже разобран и
 * валидирован на фронте (levenshtein.ts); здесь только сериализация.
 */
export function buildLevenshteinRunURL(scenario: LevenshteinScenario): string {
  const params = new URLSearchParams({
    source: scenario.source,
    target: scenario.target,
  });
  return runURL("levenshtein", params);
}

/**
 * Разобрать тело ошибки от бэкенда (application/json, поле "error").
 * Если тело не JSON или формат не тот — возвращает null, и вызывающий
 * решает, как показать ошибку.
 */
export function parseError(body: string): string | null {
  try {
    const obj = JSON.parse(body) as Record<string, unknown>;
    if (typeof obj.error === "string") return obj.error;
    return null;
  } catch {
    return null;
  }
}