// Парсинг входа Дейкстры на клиенте (зеркало visual/server/dijkstra.go):
// ловим ошибки ввода до Run; сервер перепроверяет — он авторитетен.
// Вход: vertices — целое 1..20, edges — тройки «u v weight» по одной на
// строку (пустая строка — граф без рёбер), directed — ровно true|false,
// обязательный start и необязательный target. Лимиты — 1..20 вершин,
// не более 100 рёбер и веса 0..1000; отрицательные веса, дубликаты и
// неверные индексы отклоняются до Run как на сервере.
//
// Токенизация строк совпадает с сервером: splitScenarioFields воспроизводит
// Go-семантику strings.Fields (пробельные символы Go), поэтому клиент и
// сервер делят строку на одни и те же токены. Числа — грамматика Go
// strconv.Atoi из общего модуля decimalInteger.ts.

import { parseDecimalInteger } from "./decimalInteger";
import { splitScenarioFields } from "./scenarioFields";

/** Ограничения входа — как на сервере (visual/server/dijkstra.go). */
export const MIN_DIJKSTRA_VERTICES = 1;
export const MAX_DIJKSTRA_VERTICES = 20;
export const MAX_DIJKSTRA_EDGES = 100;
export const DIJKSTRA_WEIGHT_MIN = 0;
export const DIJKSTRA_WEIGHT_MAX = 1000;

/** Одно взвешенное ребро ввода: пара вершин и вес. */
export interface DijkstraEdgeInput {
  u: number;
  v: number;
  weight: number;
}

/** Поля формы Дейкстры — сырые строки ввода. */
export interface DijkstraFormFields {
  vertices: string;
  edges: string;
  directed: string;
  start: string;
  /** Необязательная цель; пустая строка — цели нет. */
  target?: string;
}

/** Разобранный и валидированный сценарий Дейкстры. */
export interface DijkstraScenario {
  vertices: number;
  edges: DijkstraEdgeInput[];
  directed: boolean;
  start: number;
  /** Цель; null — не задана. */
  target: number | null;
}

/** Разобрать число вершин: целое в диапазоне 1..20. */
export function parseDijkstraVertices(raw: string): number {
  const n = parseDijkstraInt(raw, "vertices");
  if (n < MIN_DIJKSTRA_VERTICES || n > MAX_DIJKSTRA_VERTICES) {
    throw new Error(
      `vertices должна быть от ${MIN_DIJKSTRA_VERTICES} до ${MAX_DIJKSTRA_VERTICES}, получено ${n}`,
    );
  }
  return n;
}

/**
 * Разобрать список рёбер: тройки «u v weight» по одной на строку, пустые
 * строки игнорируются. Вершины пары — целые в диапазоне 0..vertices-1;
 * вес — целое 0..1000; дубликат отклоняется с учётом режима (в undirected
 * (u, v) и (v, u) — одно и то же ребро, в directed — разные). Рёбер — не
 * более 100.
 */
export function parseDijkstraEdgesInput(
  raw: string,
  vertices: number,
  directed: boolean,
): DijkstraEdgeInput[] {
  const edges: DijkstraEdgeInput[] = [];
  const seen = new Set<string>();
  raw.split("\n").forEach((line, i) => {
    const fields = splitScenarioFields(line);
    if (fields.length === 0) return; // пустая строка — не ребро
    const lineNo = i + 1;
    if (fields.length !== 3) {
      throw new Error(
        `строка ${lineNo}: ожидается ровно три числа «u v weight», получено «${fields.join(" ")}»`,
      );
    }
    const u = parseDijkstraLineInt(fields[0], "ребро", lineNo, "тройка целых «u v weight»");
    const v = parseDijkstraLineInt(fields[1], "ребро", lineNo, "тройка целых «u v weight»");
    const weight = parseDijkstraLineInt(fields[2], "weight", lineNo, "вес — одно целое число");
    if (u < 0 || u >= vertices || v < 0 || v >= vertices) {
      throw new Error(`строка ${lineNo}: ребро (${u} ${v}) вне диапазона вершин 0..${vertices - 1}`);
    }
    if (weight < DIJKSTRA_WEIGHT_MIN || weight > DIJKSTRA_WEIGHT_MAX) {
      throw new Error(
        `строка ${lineNo}: вес ${weight} вне диапазона ${DIJKSTRA_WEIGHT_MIN}..${DIJKSTRA_WEIGHT_MAX} (отрицательные веса недопустимы для Дейкстры)`,
      );
    }
    if (edges.length === MAX_DIJKSTRA_EDGES) {
      throw new Error(
        `рёбер больше ${MAX_DIJKSTRA_EDGES}: первая лишняя пара — на строке ${lineNo}; разрешено не более ${MAX_DIJKSTRA_EDGES} рёбер`,
      );
    }
    // Дубликат — с учётом режима; вес в ключ не входит: другое значение
    // веса — тот же дубликат ребра.
    const key = !directed && u > v ? `${v} ${u}` : `${u} ${v}`;
    if (seen.has(key)) {
      throw new Error(
        `строка ${lineNo}: дубликат ребра (${u} ${v}) — в undirected (u, v) и (v, u) одно и то же ребро, в directed противоположные направления — разные рёбра`,
      );
    }
    seen.add(key);
    edges.push({ u, v, weight });
  });
  return edges;
}

/** Разобрать режим графа (directed): ровно true или false. */
export function parseDijkstraDirected(raw: string): boolean {
  if (raw === "true") return true;
  if (raw === "false") return false;
  throw new Error(`параметр directed должен быть ровно true или false, получено «${raw}»`);
}

/**
 * Разобрать весь сценарий Дейкстры (зеркало parseDijkstraInput сервера):
 * vertices 1..20, рёбра с весами 0..1000, обязательный start и
 * необязательный target в диапазоне 0..vertices-1.
 */
export function parseDijkstraScenario(fields: DijkstraFormFields): DijkstraScenario {
  const vertices = parseDijkstraVertices(fields.vertices);
  const directed = parseDijkstraDirected(fields.directed);
  const edges = parseDijkstraEdgesInput(fields.edges, vertices, directed);

  if (fields.start.trim() === "") {
    throw new Error(
      `параметр start обязателен: стартовая вершина в диапазоне 0..${vertices - 1}`,
    );
  }
  const start = parseDijkstraInt(fields.start, "start");
  if (start < 0 || start >= vertices) {
    throw new Error(`start ${start} вне диапазона вершин 0..${vertices - 1}`);
  }

  let target: number | null = null;
  if (fields.target !== undefined && fields.target.trim() !== "") {
    target = parseDijkstraInt(fields.target, "target");
    if (target < 0 || target >= vertices) {
      throw new Error(`target ${target} вне диапазона вершин 0..${vertices - 1}`);
    }
  }

  return { vertices, edges, directed, start, target };
}

/** Общий разбор целого поля сценария с сообщением в духе сервера. */
function parseDijkstraInt(raw: string, field: string): number {
  const result = parseDecimalInteger(raw);
  if (!result.ok) {
    if (result.reason === "syntax") {
      throw new Error(
        `не удалось разобрать «${result.input}» как целое число: ${field} — одно целое число`,
      );
    }
    throw new Error(
      `значение ${field} за пределами точного диапазона JavaScript: поддерживаются целые от -${Number.MAX_SAFE_INTEGER} до ${Number.MAX_SAFE_INTEGER}`,
    );
  }
  return result.value;
}

/** Разбор целого поля строки ребра с номером строки и контекстом. */
function parseDijkstraLineInt(
  raw: string,
  field: string,
  lineNo: number,
  hint: string,
): number {
  const result = parseDecimalInteger(raw);
  if (!result.ok) {
    if (result.reason === "syntax") {
      throw new Error(
        `строка ${lineNo}: не удалось разобрать «${result.input}» как целое число: ${field} — ${hint}`,
      );
    }
    throw new Error(
      `строка ${lineNo}: значение ${field} за пределами точного диапазона JavaScript: поддерживаются целые от -${Number.MAX_SAFE_INTEGER} до ${Number.MAX_SAFE_INTEGER}`,
    );
  }
  return result.value;
}
