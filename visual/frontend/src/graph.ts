// Парсинг входа графа на клиенте (зеркало visual/server/graph.go):
// ловим ошибки ввода до Run; сервер перепроверяет — он авторитетен.
// Вход: vertices — целое 0..20, edges — пары «u v» по одной на строку
// (пустая строка — граф без рёбер), directed — ровно true|false,
// mode — ровно dfs|bfs|cycles, start — обязателен для dfs/bfs и запрещён
// в cycles, target — необязателен и только для bfs. Лимиты — 20 вершин
// и 100 рёбер, как на сервере.
//
// Числа — грамматика Go strconv.Atoi из общего модуля decimalInteger.ts.

import { parseDecimalInteger } from "./decimalInteger";

/** Ограничения входа — как на сервере (visual/server/graph.go). */
export const MAX_GRAPH_VERTICES = 20;
export const MAX_GRAPH_EDGES = 100;

/** Режимы маршрута /api/run/graph — как на сервере (render.GraphMode*). */
export const GRAPH_MODES = ["dfs", "bfs", "cycles"] as const;
export type GraphMode = (typeof GRAPH_MODES)[number];

/** Страж типа: режим — элемент канонического списка. */
export function isGraphMode(value: string): value is GraphMode {
  return (GRAPH_MODES as readonly string[]).includes(value);
}

/** Одно ребро ввода: пара вершин в направлении записи. */
export interface GraphEdgeInput {
  u: number;
  v: number;
}

/** Поля формы графа — сырые строки ввода. */
export interface GraphFormFields {
  vertices: string;
  edges: string;
  directed: string;
  mode: string;
  start: string;
  /** Поле цели формы графа; осмыслен только для bfs (в dfs/cycles скрыто). */
  target?: string;
}

/** Разобранный и валидированный сценарий графа. */
export interface GraphScenario {
  vertices: number;
  edges: GraphEdgeInput[];
  directed: boolean;
  mode: GraphMode;
  /** Стартовая вершина dfs/bfs; в cycles параметр не задаётся — null. */
  start: number | null;
  /** Осмыслен только для bfs; в остальных режимах null. */
  target: number | null;
}

/**
 * Разобрать число вершин: целое в визуальном диапазоне 0..20 (0 — пустой
 * граф). Бросает Error с понятным сообщением (зеркало сервера).
 */
export function parseGraphVertices(raw: string): number {
  const n = parseGraphInt(raw, "vertices");
  if (n < 0 || n > MAX_GRAPH_VERTICES) {
    throw new Error(`vertices должна быть от 0 до ${MAX_GRAPH_VERTICES}, получено ${n}`);
  }
  return n;
}

/**
 * Разобрать список рёбер: пары «u v» по одной на строку, пустые строки
 * игнорируются. Каждая вершина пары — целое в диапазоне 0..vertices-1;
 * дубликат отклоняется с учётом режима (в undirected (u, v) и (v, u) —
 * одно и то же ребро, в directed — разные). Рёбер — не более 100.
 */
export function parseGraphEdgesInput(raw: string, vertices: number, directed: boolean): GraphEdgeInput[] {
  const edges: GraphEdgeInput[] = [];
  const seen = new Set<string>();
  raw.split("\n").forEach((line, i) => {
    const fields = line.trim().split(/\s+/).filter((f) => f !== "");
    if (fields.length === 0) return; // пустая строка — не ребро
    const lineNo = i + 1;
    if (fields.length !== 2) {
      throw new Error(`строка ${lineNo}: ожидается ровно два числа «u v», получено «${fields.join(" ")}»`);
    }
    const u = parseGraphInt(fields[0], "edges");
    const v = parseGraphInt(fields[1], "edges");
    if (u < 0 || u >= vertices || v < 0 || v >= vertices) {
      if (vertices === 0) {
        throw new Error(
          `строка ${lineNo}: граф без вершин — добавить ребро (${u} ${v}) некуда; у пустого графа нет вершин`,
        );
      }
      throw new Error(`строка ${lineNo}: ребро (${u} ${v}) вне диапазона вершин 0..${vertices - 1}`);
    }
    if (edges.length === MAX_GRAPH_EDGES) {
      throw new Error(
        `рёбер больше ${MAX_GRAPH_EDGES}: первая лишняя пара — на строке ${lineNo}; разрешено не более ${MAX_GRAPH_EDGES} рёбер`,
      );
    }
    // Дубликат — с учётом режима графа: в undirected порядок пары не различается.
    const key = !directed && u > v ? `${v} ${u}` : `${u} ${v}`;
    if (seen.has(key)) {
      throw new Error(
        `строка ${lineNo}: дубликат ребра (${u} ${v}) — в undirected (u, v) и (v, u) одно и то же ребро, в directed противоположные направления — разные рёбра`,
      );
    }
    seen.add(key);
    edges.push({ u, v });
  });
  return edges;
}

/**
 * Разобрать режим графа: ровно dfs, bfs или cycles — без обрезки пробелов,
 * как на сервере (спека: «ровно»); пустое и обрамлённое пробелами значение
 * отклоняется. Бросает Error с понятным сообщением.
 */
export function parseGraphMode(raw: string): GraphMode {
  if (!isGraphMode(raw)) {
    throw new Error(`неизвестный режим «${raw}»: ожидается dfs, bfs или cycles`);
  }
  return raw;
}

/**
 * Разобрать режим графа (directed): ровно true или false — как шлёт select,
 * без синонимов. Бросает Error для прочих значений.
 */
export function parseGraphDirected(raw: string): boolean {
  if (raw === "true") return true;
  if (raw === "false") return false;
  throw new Error(`параметр directed должен быть ровно true или false, получено «${raw}»`);
}

/**
 * Разобрать весь сценарий графа (зеркало parseGraphInput сервера): правила
 * start/target по режиму — start обязателен для dfs/bfs и запрещён в cycles,
 * target необязателен и допустим только в bfs; dfs/bfs на пустом графе
 * (0 вершин) отклоняются — обязательный start не существует. Бросает Error
 * с понятным сообщением.
 */
export function parseGraphScenario(fields: GraphFormFields): GraphScenario {
  const mode = parseGraphMode(fields.mode);
  const vertices = parseGraphVertices(fields.vertices);
  const directed = parseGraphDirected(fields.directed);
  const edges = parseGraphEdgesInput(fields.edges, vertices, directed);

  // start и target разбираются до проверок режима: нецелое значение —
  // ошибка синтаксиса, диапазон — после (target не в каждом режиме есть).
  let start: number | null = null;
  if (fields.start.trim() !== "") {
    start = parseGraphInt(fields.start, "start");
  }
  let target: number | null = null;
  if (fields.target !== undefined && fields.target.trim() !== "") {
    target = parseGraphInt(fields.target, "target");
  }

  if (mode === "cycles") {
    if (start !== null) {
      throw new Error("параметр start не принимается в режиме cycles: сканирование начинается с наименьшей непосещённой вершины");
    }
  } else {
    // dfs и bfs на пустом графе отклоняются: обязательный start не существует.
    if (vertices === 0) {
      throw new Error(`граф без вершин: обходу ${mode} не с чего начаться — параметр start не существует`);
    }
    if (start === null) {
      throw new Error(`параметр start обязателен для режима ${mode}: стартовая вершина в диапазоне 0..${vertices - 1}`);
    }
    if (start < 0 || start >= vertices) {
      throw new Error(`start ${start} вне диапазона вершин 0..${vertices - 1}`);
    }
  }
  if (target !== null) {
    if (mode !== "bfs") {
      throw new Error(`параметр target принимается только в режиме bfs (передан в режиме ${mode})`);
    }
    if (target < 0 || target >= vertices) {
      throw new Error(`target ${target} вне диапазона вершин 0..${vertices - 1}`);
    }
  }

  return {
    vertices,
    edges,
    directed,
    mode,
    // В cycles start не задаётся (параметр запрещён) — null.
    start,
    target,
  };
}

/** Общий разбор целого с сообщением в духе сервера. */
function parseGraphInt(raw: string, field: string): number {
  const result = parseDecimalInteger(raw);
  if (!result.ok) {
    if (result.reason === "syntax") {
      throw new Error(`не удалось разобрать «${result.input}» как целое число: ${field} — одно целое число`);
    }
    throw new Error(`значение ${field} за пределами точного диапазона JavaScript: поддерживаются целые от -${Number.MAX_SAFE_INTEGER} до ${Number.MAX_SAFE_INTEGER}`);
  }
  return result.value;
}
