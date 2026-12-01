// Тест шва фронта (docs/SPEC.md): рендер кадров kind="graph" — снимки
// зеркалят серверные кадры (visual/render/graph.go): круговая раскладка,
// рёбра с проверяемым ребром шага, состояние режимов (dfs — путь рекурсии;
// bfs — очередь, расстояния, кратчайший путь), посещённые вершины
// с порядком, оба представления (список и матрица смежности), изолированные
// вершины и граф без рёбер. DOM ниже публичного renderer-интерфейса
// не проверяем.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { MAX_GRAPH_EDGES, MAX_GRAPH_VERTICES } from "../src/graph";
import { isGraphFrame, renderFrame } from "../src/render";
import type { Frame, GraphSnapshot } from "../src/types";
import { makeFrame, renderToDOM } from "./renderTestHelpers";

/** Кадр kind="graph" с типизированным снимком — обёртка общего makeFrame. */
function graphFrame(data: GraphSnapshot, explanation = "пояснение шага"): Frame {
  return makeFrame("graph", data, explanation);
}

/** Позиции на единичной окружности — детерминированная круговая раскладка:
 * вершина 0 наверху, остальные по часовой стрелке. */
function circlePositions(n: number): GraphSnapshot["vertices"] {
  return Array.from({ length: n }, (_, i) => {
    const angle = -Math.PI / 2 + (2 * Math.PI * i) / n;
    return { id: i, x: Math.cos(angle), y: Math.sin(angle) };
  });
}

/** Зеркало render.ts: единичная окружность → общие координаты SVG/ячеек —
 * единичная окружность вписывается в поля раскладки 16..84 внутри
 * viewBox 0..100 (петля и ячейки вершин не выходят за холст). */
const GRAPH_LAYOUT_MARGIN = 16;
function canvasPt(c: number): number {
  return GRAPH_LAYOUT_MARGIN + (c + 1) * (50 - GRAPH_LAYOUT_MARGIN);
}

/** Полусторона ячейки вершины в процентах холста — зеркало style.css
 * (.graph-node: сторона 6.4%) и render.ts (GRAPH_NODE_HALF_SIDE = 3.2
 * единицы viewBox). */
const GRAPH_NODE_HALF_SIDE = 3.2;

/** Масштаб подсветки активной вершины — зеркало render.ts
 * (GRAPH_NODE_ACTIVE_SCALE): renderer пишет его в inline transform
 * ячейки вершины. */
const GRAPH_NODE_ACTIVE_SCALE = 1.1;

/** Масштаб подсветки посещённой вершины — зеркало render.ts
 * (GRAPH_NODE_VISITED_SCALE): renderer пишет его в inline transform
 * ячейки вершины. */
const GRAPH_NODE_VISITED_SCALE = 1.05;

/**
 * bbox дуги из атрибута d («M sx sy A r r 0 large sweep ex ey») — так, как
 * её разрешает браузер: центр — одна из двух точек, отстоящих от середины
 * хорды на h; флаги large/sweep выбирают центр и направление прохода.
 * Крайние точки дуги — её концы плюс осевые направления (0°, 90°, 180°,
 * 270° от центра), лежащие на дуге.
 */
function arcBBox(d: string): [number, number, number, number] {
  const nums = (d.match(/-?\d+(?:\.\d+)?(?:e[+-]?\d+)?/g) ?? []).map(Number);
  if (nums.length !== 9) throw new Error(`не парсится d: ${d}`);
  const [sx, sy, r, , , largeArc, sweep, ex, ey] = nums;
  const mx = (sx + ex) / 2;
  const my = (sy + ey) / 2;
  const dx = ex - sx;
  const dy = ey - sy;
  const chord = Math.hypot(dx, dy);
  if (chord === 0) throw new Error("нулевая хорда дуги");
  const h = Math.sqrt(Math.max(0, r * r - (chord / 2) ** 2));
  const centers: [number, number][] = [
    [mx - (dy * h) / chord, my + (dx * h) / chord],
    [mx + (dy * h) / chord, my - (dx * h) / chord],
  ];
  const angleOf = (c: [number, number], x: number, y: number) => Math.atan2(y - c[1], x - c[0]);
  // Длина прохода от S к E в направлении sweep (со знаком).
  const spanOf = (c: [number, number]) => {
    let span = angleOf(c, ex, ey) - angleOf(c, sx, sy);
    if (sweep === 1) while (span < 0) span += 2 * Math.PI;
    else while (span > 0) span -= 2 * Math.PI;
    return span;
  };
  // large=1 требует дугу длиннее π; из двух центров годится ровно один.
  const wantLarge = largeArc === 1;
  const center = centers.find((c) => Math.abs(spanOf(c)) > Math.PI === wantLarge);
  if (center === undefined) throw new Error(`флаги дуги не сходятся: ${d}`);
  const span = spanOf(center);
  const a1 = angleOf(center, sx, sy);
  // Разница углов нормализуется в [0, 2π) по модулю: экстремум может
  // отстоять от начала дуги «через ноль» — сырая разность тогда превышает
  // 2π (или отрицательна), и старая нормализация «только вверх» пропускала
  // такие точки — bbox дуги получался обрезанным, и тест пропускал петли,
  // клипающиеся краем холста.
  const TWO_PI = 2 * Math.PI;
  const covers = (a: number) => {
    const raw = (a - a1) * (sweep === 1 ? 1 : -1);
    const diff = ((raw % TWO_PI) + TWO_PI) % TWO_PI;
    return diff <= Math.abs(span) + 1e-9;
  };
  const xs = [sx, ex];
  const ys = [sy, ey];
  for (let k = 0; k < 4; k++) {
    const a = (k * Math.PI) / 2;
    if (covers(a)) {
      xs.push(center[0] + r * Math.cos(a));
      ys.push(center[1] + r * Math.sin(a));
    }
  }
  return [Math.min(...xs), Math.min(...ys), Math.max(...xs), Math.max(...ys)];
}

/** Ячейка вершины по идентификатору. */
function vertexCell(containerEl: HTMLElement, id: number): HTMLDivElement | null {
  return containerEl.querySelector<HTMLDivElement>(`.graph-node[data-id="${id}"]`);
}

/** Зеркало render.ts: inline transform ячейки вершины — часть публичного
 * DOM-вывода renderer (центрирование + масштаб состояния). */
function nodeTransform(scale: number): string {
  return `translate(-50%, -50%) scale(${scale})`;
}

/** Стартовый кадр известного графа: 4 вершины, рёбра квадрата без одной
 * диагонали (0-1, 0-2, 1-3, 2-3), undirected, старт 0. */
function startSnapshot(overrides: Partial<GraphSnapshot> = {}): GraphSnapshot {
  return {
    mode: "dfs",
    directed: false,
    start: 0,
    vertices: circlePositions(4),
    edges: [
      { from: 0, to: 1 },
      { from: 0, to: 2 },
      { from: 1, to: 3 },
      { from: 2, to: 3 },
    ],
    adjacencyList: [
      [1, 2],
      [0, 3],
      [0, 3],
      [1, 2],
    ],
    matrix: [
      [0, 1, 1, 0],
      [1, 0, 0, 1],
      [1, 0, 0, 1],
      [0, 1, 1, 0],
    ],
    active: -1,
    path: [],
    queue: [],
    dist: [],
    visited: [],
    edgeCheck: null,
    colors: [],
    witness: null,
    operation: "",
    result: "",
    target: -1,
    ...overrides,
  };
}

/** Стартовый кадр BFS того же известного графа: расстояния ещё -1, цель 3. */
function bfsStartSnapshot(overrides: Partial<GraphSnapshot> = {}): GraphSnapshot {
  return startSnapshot({
    mode: "bfs",
    target: 3,
    dist: [-1, -1, -1, -1],
    ...overrides,
  });
}

/** Кадр cycles на пустом графе (зеркало render.GraphCyclesRun):
 * старта нет (-1), топология честно пуста, итог — «циклов нет». */
function cyclesEmptySnapshot(overrides: Partial<GraphSnapshot> = {}): GraphSnapshot {
  return {
    mode: "cycles",
    directed: true,
    start: -1,
    target: -1,
    vertices: [],
    edges: [],
    adjacencyList: [],
    matrix: [],
    active: -1,
    path: [],
    queue: [],
    dist: [],
    visited: [],
    edgeCheck: null,
    colors: [],
    witness: null,
    operation: "",
    result: "циклов нет",
    ...overrides,
  };
}

/** Кадр cycles на непустом графе: старта нет (-1), раскраска по вершинам. */
function cyclesSnapshot(overrides: Partial<GraphSnapshot> = {}): GraphSnapshot {
  return startSnapshot({
    mode: "cycles",
    start: -1,
    colors: ["white", "white", "white", "white"],
    ...overrides,
  });
}

describe("isGraphFrame: снимки графа", () => {
  it("принимает стартовый и шаговые кадры", () => {
    expect(isGraphFrame(graphFrame(startSnapshot()))).toBe(true);
    expect(
      isGraphFrame(
        graphFrame({
          ...startSnapshot(),
          active: 1,
          path: [0, 1],
          visited: [{ vertex: 0, position: 1 }],
          edgeCheck: { from: 0, to: 1, state: "discover" },
          operation: "ребро 0→1",
        }),
      ),
    ).toBe(true);
  });

  it("отвергает неизвестное состояние ребра и битые ссылки", () => {
    const badState = {
      ...startSnapshot(),
      edgeCheck: { from: 0, to: 1, state: "revisit" },
    } as unknown as GraphSnapshot;
    expect(isGraphFrame(graphFrame(badState))).toBe(false);

    const badRef = startSnapshot({
      edges: [{ from: 0, to: 9 }],
    });
    expect(isGraphFrame(graphFrame(badRef))).toBe(false);

    const badPath = startSnapshot({ path: [0, 9] });
    expect(isGraphFrame(graphFrame(badPath))).toBe(false);

    const badActive = startSnapshot({ active: -2 });
    expect(isGraphFrame(graphFrame(badActive))).toBe(false);
  });

  it("принимает кадр cycles: start -1 без пользовательского старта", () => {
    expect(isGraphFrame(graphFrame(cyclesEmptySnapshot()))).toBe(true);
    // В cycles пользовательского старта нет: start = -1 и на непустом графе.
    expect(isGraphFrame(graphFrame(cyclesSnapshot()))).toBe(true);
    // В dfs/bfs старт обязан существовать, поэтому -1 там недопустим.
    const badStart = startSnapshot({ start: -1 });
    expect(isGraphFrame(graphFrame(badStart))).toBe(false);
  });

  it("отвергает битые colors и witness", () => {
    // colors обязателен массивом; в cycles — по числу вершин, вне cycles пуст.
    const missingColors = {
      ...startSnapshot(),
      colors: undefined,
    } as unknown as GraphSnapshot;
    expect(isGraphFrame(graphFrame(missingColors))).toBe(false);
    expect(isGraphFrame(graphFrame(cyclesSnapshot({ colors: ["white", "gray"] })))).toBe(false);
    const badColor = {
      ...cyclesSnapshot(),
      colors: ["white", "pink", "white", "white"],
    } as unknown as GraphSnapshot;
    expect(isGraphFrame(graphFrame(badColor))).toBe(false);
    expect(isGraphFrame(graphFrame(startSnapshot({ colors: ["white"] })))).toBe(false);
    // witness — null или ребро существующих вершин, только в cycles.
    expect(
      isGraphFrame(
        graphFrame(cyclesSnapshot({ witness: { from: 2, to: 0 }, active: -1 })),
      ),
    ).toBe(true);
    expect(
      isGraphFrame(graphFrame(cyclesSnapshot({ witness: { from: 2, to: 9 } }))),
    ).toBe(false);
    expect(isGraphFrame(graphFrame(startSnapshot({ witness: { from: 0, to: 1 } })))).toBe(false);
  });

  it("принимает unknown как диагностический цвет, прочие значения — нет", () => {
    // unknown — sentinel сервера для цвета вне white/gray/black: кадр
    // валиден, чтобы ошибка была видна в раскраске.
    expect(
      isGraphFrame(graphFrame(cyclesSnapshot({ colors: ["white", "unknown", "gray", "black"] }))),
    ).toBe(true);
    // Валидация остальных строк не ослаблена: регистр и опечатки не проходят.
    const wrongCase = {
      ...cyclesSnapshot(),
      colors: ["white", "Unknown", "gray", "black"],
    } as unknown as GraphSnapshot;
    expect(isGraphFrame(graphFrame(wrongCase))).toBe(false);
    const typo = {
      ...cyclesSnapshot(),
      colors: ["white", "unknwon", "gray", "black"],
    } as unknown as GraphSnapshot;
    expect(isGraphFrame(graphFrame(typo))).toBe(false);
  });

  it("отвергает нестроковый result", () => {
    const badResult = {
      ...startSnapshot(),
      result: 42,
    } as unknown as GraphSnapshot;
    expect(isGraphFrame(graphFrame(badResult))).toBe(false);
  });

  it("отвергает вершины не 0..n-1, неуникальные id и кривые представления", () => {
    // Пропущенная вершина 1: нумерация не подряд.
    const gap = startSnapshot({
      vertices: [circlePositions(2)[0], circlePositions(4)[2]],
      adjacencyList: [[], []],
      matrix: [
        [0, 0],
        [0, 0],
      ],
    });
    expect(isGraphFrame(graphFrame(gap))).toBe(false);

    const duplicate = startSnapshot({
      vertices: [circlePositions(1)[0], circlePositions(1)[0]],
      adjacencyList: [[], []],
      matrix: [
        [0, 0],
        [0, 0],
      ],
    });
    expect(isGraphFrame(graphFrame(duplicate))).toBe(false);

    // Матрица не квадратная / не согласована с числом вершин.
    const badMatrix = startSnapshot({ matrix: [[0, 1]] });
    expect(isGraphFrame(graphFrame(badMatrix))).toBe(false);

    // Список смежности не той длины.
    const badList = startSnapshot({ adjacencyList: [[1]] });
    expect(isGraphFrame(graphFrame(badList))).toBe(false);

    // Соседи не по возрастанию.
    const unsorted = startSnapshot({ adjacencyList: [[2, 1], [0, 3], [0, 3], [1, 2]] });
    expect(isGraphFrame(graphFrame(unsorted))).toBe(false);

    // Ячейка матрицы не 0/1.
    const badCell = startSnapshot({
      matrix: [
        [0, 2, 0, 0],
        [1, 0, 0, 1],
        [1, 0, 0, 1],
        [0, 1, 1, 0],
      ],
    });
    expect(isGraphFrame(graphFrame(badCell))).toBe(false);
  });
});

describe("renderFrame: стартовый кадр и круговая раскладка", () => {
  it("рисует все вершины на позициях снимка, стартовый кадр без подсветок", () => {
    const { ok, explanationEl, containerEl } = renderToDOM(
      graphFrame(startSnapshot(), "Рекурсивный DFS на неориентированном графе"),
    );
    expect(ok).toBe(true);
    expect(explanationEl.textContent).toContain("Рекурсивный DFS");
    for (let id = 0; id < 4; id++) {
      expect(vertexCell(containerEl, id)).not.toBeNull();
    }
    // Позиции вершин — из снимка: единичная окружность → проценты холста.
    const top = vertexCell(containerEl, 0) as HTMLDivElement; // y = -1 → верх
    expect(top.style.top).toBe(`${canvasPt(-1)}%`);
    expect(top.style.left).toBe(`${canvasPt(0)}%`);
    // Активной вершины и посещённых на старте нет.
    expect(containerEl.querySelectorAll(".graph-node.active")).toHaveLength(0);
    expect(containerEl.querySelectorAll(".graph-node.visited")).toHaveLength(0);
    expect(containerEl.querySelectorAll(".graph-edge-check")).toHaveLength(0);
  });

  it("рисует все рёбра ввода и состояние режима со стартом", () => {
    const { containerEl } = renderToDOM(graphFrame(startSnapshot()));
    const edges = containerEl.querySelectorAll("line.graph-edge");
    expect(edges).toHaveLength(4);
    expect(containerEl.querySelector("line.graph-edge[data-edge='0-1']")).not.toBeNull();
    expect(containerEl.querySelector("line.graph-edge[data-edge='2-3']")).not.toBeNull();
    expect(containerEl.querySelector(".graph-mode")?.textContent).toContain("Режим: dfs");
    expect(containerEl.querySelector(".graph-mode")?.textContent).toContain("неориентированный");
    expect(containerEl.querySelector(".graph-mode")?.textContent).toContain("старт: 0");
  });

  it("изолированные вершины рисуются рядом с рёберными", () => {
    const snap = startSnapshot({
      vertices: circlePositions(5),
      edges: [{ from: 0, to: 1 }],
      adjacencyList: [[1], [0], [], [], []],
      matrix: [
        [0, 1, 0, 0, 0],
        [1, 0, 0, 0, 0],
        [0, 0, 0, 0, 0],
        [0, 0, 0, 0, 0],
        [0, 0, 0, 0, 0],
      ],
    });
    const { containerEl } = renderToDOM(graphFrame(snap));
    expect(containerEl.querySelectorAll(".graph-node")).toHaveLength(5);
    expect(vertexCell(containerEl, 4)).not.toBeNull(); // изолированная вершина нарисована
    expect(containerEl.querySelectorAll("line.graph-edge")).toHaveLength(1);
  });

  it("граф без рёбер: вершины нарисованы, рёбер и соседей нет", () => {
    const snap = startSnapshot({
      vertices: circlePositions(3),
      edges: [],
      adjacencyList: [[], [], []],
      matrix: [
        [0, 0, 0],
        [0, 0, 0],
        [0, 0, 0],
      ],
    });
    const { containerEl } = renderToDOM(graphFrame(snap));
    expect(containerEl.querySelectorAll(".graph-node")).toHaveLength(3);
    expect(containerEl.querySelectorAll("line.graph-edge")).toHaveLength(0);
    // Строки списка смежности есть у каждой вершины, соседей нет.
    expect(containerEl.querySelectorAll(".graph-adj-row")).toHaveLength(3);
    expect(containerEl.querySelectorAll(".graph-adj-neighbor")).toHaveLength(0);
  });

  it("оба представления присутствуют в DOM: список и матрица", () => {
    const { containerEl } = renderToDOM(graphFrame(startSnapshot()));
    expect(containerEl.querySelector(".graph-representation-label")?.textContent).toContain(
      "Список смежности",
    );
    const rows = containerEl.querySelectorAll(".graph-adj-row");
    expect(rows).toHaveLength(4);
    expect(rows[0].textContent).toBe("0:12");
    expect(containerEl.querySelectorAll(".graph-matrix-row")).toHaveLength(4);
    expect(containerEl.querySelectorAll(".graph-matrix-cell")).toHaveLength(16);
    expect(containerEl.querySelectorAll(".graph-matrix-cell")[1]?.textContent).toBe("1");
  });
});

describe("renderFrame: шаги DFS", () => {
  it("подсвечивает активную вершину, путь рекурсии и посещённые с номерами", () => {
    const snap = startSnapshot({
      active: 3,
      path: [0, 1, 3],
      visited: [
        { vertex: 0, position: 1 },
        { vertex: 1, position: 2 },
        { vertex: 3, position: 3 },
      ],
      operation: "ребро 1→3",
    });
    const { containerEl } = renderToDOM(graphFrame(snap));
    expect(vertexCell(containerEl, 3)?.classList.contains("active")).toBe(true);
    expect(vertexCell(containerEl, 0)?.classList.contains("on-path")).toBe(true);
    expect(vertexCell(containerEl, 1)?.classList.contains("on-path")).toBe(true);
    expect(vertexCell(containerEl, 3)?.classList.contains("on-path")).toBe(true);
    expect(vertexCell(containerEl, 2)?.classList.contains("on-path")).toBe(false);
    expect(vertexCell(containerEl, 3)?.dataset.visitedPosition).toBe("3");
    expect(vertexCell(containerEl, 2)?.classList.contains("visited")).toBe(false);
    expect(containerEl.querySelector(".operation")?.textContent).toBe("Шаг: ребро 1→3");
  });

  it("подсвечивает проверяемое ребро с состоянием discover и skip", () => {
    const discover = renderToDOM(
      graphFrame({
        ...startSnapshot(),
        edgeCheck: { from: 0, to: 1, state: "discover" },
      }),
    );
    const line = discover.containerEl.querySelector("line.graph-edge[data-edge='0-1']");
    expect(line?.classList.contains("active")).toBe(true);
    expect(line?.getAttribute("data-state")).toBe("discover");
    expect(discover.containerEl.querySelector(".graph-edge-check")?.textContent).toBe(
      "Проверка ребра: 0→1 — вершина не посещена — углубляемся",
    );
    // Другие рёбра не подсвечены.
    expect(
      discover.containerEl.querySelector("line.graph-edge[data-edge='2-3']")?.classList.contains("active"),
    ).toBe(false);

    const skip = renderToDOM(
      graphFrame({
        ...startSnapshot(),
        edgeCheck: { from: 1, to: 0, state: "skip" },
      }),
    );
    // Ребро ввода 0→1 — то же ребро, что и обратная запись 1→0: подсвечена
    // нарисованная линия ввода.
    const skipLine = skip.containerEl.querySelector("line.graph-edge[data-edge='0-1']");
    expect(skipLine?.classList.contains("active")).toBe(true);
    expect(skipLine?.getAttribute("data-state")).toBe("skip");
    expect(skip.containerEl.querySelector(".graph-edge-check")?.textContent).toBe(
      "Проверка ребра: 1→0 — вершина уже посещена — пропускаем",
    );
  });

  it("directed-граф рисует стрелки, undirected — нет", () => {
    const directed = renderToDOM(graphFrame(startSnapshot({ directed: true })));
    expect(directed.containerEl.querySelector("marker#graph-arrow")).not.toBeNull();
    expect(
      directed.containerEl.querySelector("line.graph-edge")?.getAttribute("marker-end"),
    ).toBe("url(#graph-arrow)");
    expect(directed.containerEl.querySelector(".graph-mode")?.textContent).toContain(
      "ориентированный",
    );

    const undirected = renderToDOM(graphFrame(startSnapshot()));
    expect(undirected.containerEl.querySelector("marker#graph-arrow")).toBeNull();
    expect(
      undirected.containerEl.querySelector("line.graph-edge")?.getAttribute("marker-end"),
    ).toBeNull();
  });

  it("остриё directed-ребра не прячется под квадратной ячейкой цели (regression)", () => {
    // Линия directed-ребра больше не идёт center-to-center: она обрезается у
    // границы ячейки цели, чтобы стрелка (marker-end) не тонула под
    // непрозрачной ячейкой вершины. Ячейка — скруглённый КВАДРАТ со стороной
    // 6.4% холста (полусторона 3.2 единицы viewBox), активная вершина
    // рисуется с масштабом 1.1 — поэтому геометрия проверяется против
    // квадрата (max(|dx|, |dy|) от центра цели), а не против радиальной
    // окружности: на диагональных рёбрах n=4 (ребро 0→1 идёт ровно под 45°)
    // старая радиальная обрезка 4.3 оставляла остриё внутри квадрата
    // (4.3·cos45° ≈ 3.04 < 3.2), а радиальная проверка это пропускала.
    const checkArrow = (snapshot: GraphSnapshot, containerEl: HTMLElement) => {
      const marker = containerEl.querySelector("marker#graph-arrow");
      expect(marker).not.toBeNull();
      // Остриё (x=10 в marker viewBox 0..10) выдаётся за конец линии на
      // (10 - refX) * markerWidth / 10 единиц viewBox по направлению линии;
      // треугольник тянется от острия назад по линии на markerWidth единиц
      // и имеет полуширину markerWidth / 2.
      const refX = Number(marker?.getAttribute("refX"));
      const markerWidth = Number(marker?.getAttribute("markerWidth"));
      const tipPastEnd = (10 - refX) * (markerWidth / 10);
      for (const e of snapshot.edges) {
        const line = containerEl.querySelector(`line.graph-edge[data-edge='${e.from}-${e.to}']`);
        expect(line).not.toBeNull();
        const x1 = Number(line?.getAttribute("x1"));
        const y1 = Number(line?.getAttribute("y1"));
        const x2 = Number(line?.getAttribute("x2"));
        const y2 = Number(line?.getAttribute("y2"));
        // Центр ячейки цели — из позиционирования самой ячейки (viewBox
        // 0..100 растянут на квадратный холст, поэтому проценты ячейки
        // совпадают с единицами viewBox; ячейка центрирована
        // translate(-50%, -50%)).
        const cell = vertexCell(containerEl, e.to) as HTMLDivElement;
        const cx = parseFloat(cell.style.left);
        const cy = parseFloat(cell.style.top);
        const full = Math.hypot(cx - x1, cy - y1);
        // Направление линии source→target и нормаль к ней.
        const ux = (cx - x1) / full;
        const uy = (cy - y1) / full;
        const nx = -uy;
        const ny = ux;
        // Остриё маркера — на линии или чуть за её концом.
        const tipX = x2 + ux * tipPastEnd;
        const tipY = y2 + uy * tipPastEnd;
        // Полусторона ячейки цели: активная (×1.1) и посещённая (×1.05)
        // вершины рисуются крупнее базовой ячейки, active старше visited.
        const toVisited = snapshot.visited.some((item) => item.vertex === e.to);
        const half =
          GRAPH_NODE_HALF_SIDE *
          (snapshot.active === e.to ? GRAPH_NODE_ACTIVE_SCALE : toVisited ? GRAPH_NODE_VISITED_SCALE : 1);
        const squareDist = (px: number, py: number) =>
          Math.max(Math.abs(px - cx), Math.abs(py - cy));
        // Остриё — на границе квадрата ячейки цели: снаружи непрозрачной
        // ячейки (скруглённые углы срезают квадрат внутрь) и не оторвано
        // от неё — ребро остаётся присоединённым к вершине.
        expect(squareDist(tipX, tipY)).toBeGreaterThanOrEqual(half - 1e-9);
        expect(squareDist(tipX, tipY)).toBeLessThanOrEqual(half + 1e-6);
        // Углы основания стрелки — тоже вне квадрата ячейки: вся стрелка
        // лежит снаружи, на линии.
        const baseX = tipX - ux * markerWidth;
        const baseY = tipY - uy * markerWidth;
        for (const side of [1, -1]) {
          const cornerX = baseX + nx * ((markerWidth / 2) * side);
          const cornerY = baseY + ny * ((markerWidth / 2) * side);
          expect(squareDist(cornerX, cornerY)).toBeGreaterThanOrEqual(half - 1e-9);
        }
        // Обрезка не съела ребро: линия осталась длиной не меньше полустороны.
        expect(Math.hypot(x2 - x1, y2 - y1)).toBeGreaterThanOrEqual(GRAPH_NODE_HALF_SIDE);
      }
    };
    // Стартовый кадр: остриё у границы обычной ячейки, включая диагональные
    // рёбра 0→1 и 1→3.
    const startSnap = startSnapshot({ directed: true });
    const startDom = renderToDOM(graphFrame(startSnap));
    checkArrow(startSnap, startDom.containerEl);
    // Кадр с активной вершиной 1 — целью диагонального ребра 0→1:
    // разросшаяся (×1.1) ячейка не прячет остриё.
    const activeSnap: GraphSnapshot = {
      ...startSnapshot({ directed: true }),
      active: 1,
      path: [0, 1],
      visited: [{ vertex: 0, position: 1 }],
    };
    const activeDom = renderToDOM(graphFrame(activeSnap));
    checkArrow(activeSnap, activeDom.containerEl);
    // Реальный кадр выхода из вершины 1 (после разбора её поддерева —
    // выхода из 3): активной снова стала 0, вершина 1 остаётся посещённой,
    // но уже не активна — ячейка рисуется с масштабом 1.05. Диагональное
    // ребро 0→1 целился бы в границу базовой ячейки (3.2) и прятал остриё
    // под разросшейся посещённой ячейкой (3.2·1.05 ≈ 3.36): обрезка
    // учитывает масштаб посещённой цели.
    const visitedSnap: GraphSnapshot = {
      ...startSnapshot({ directed: true }),
      active: 0,
      path: [0],
      visited: [
        { vertex: 0, position: 1 },
        { vertex: 1, position: 2 },
        { vertex: 3, position: 3 },
      ],
    };
    const visitedDom = renderToDOM(graphFrame(visitedSnap));
    const visitedCell = vertexCell(visitedDom.containerEl, 1);
    expect(visitedCell?.classList.contains("visited")).toBe(true);
    expect(visitedCell?.classList.contains("active")).toBe(false);
    checkArrow(visitedSnap, visitedDom.containerEl);
    // Вход в уже посещённую вершину: цель ребра 0→1 и активна, и
    // посещённа. Precedence: масштаб active (1.1) старше visited (1.05) —
    // тот же graphNodeScale, что в inline transform ячейки: обрезка
    // считает полусторону ×1.1, остриё стоит на границе активной ячейки —
    // не под разросшейся ячейкой и не оторвано от неё.
    const bothSnap: GraphSnapshot = {
      ...startSnapshot({ directed: true }),
      active: 1,
      path: [0, 1],
      visited: [
        { vertex: 0, position: 1 },
        { vertex: 1, position: 2 },
      ],
    };
    const bothDom = renderToDOM(graphFrame(bothSnap));
    const bothCell = vertexCell(bothDom.containerEl, 1);
    expect(bothCell?.classList.contains("visited")).toBe(true);
    expect(bothCell?.classList.contains("active")).toBe(true);
    checkArrow(bothSnap, bothDom.containerEl);
  });

  it("посещённая вершина: ячейка стоит в координате вершины, рёбра сходятся в её якорь (regression)", () => {
    // Центрирование и масштаб вершины — inline transform от renderer,
    // часть публичного DOM-вывода renderFrame (translate(-50%, -50%) плюс
    // масштаб состояния: active 1.1 старше visited 1.05). Inline сильнее
    // каскада style.css, поэтому generic .cell.visited со своим
    // scale(1.05) больше не может сместить центр ячейки; jsdom каскад
    // не считает, а inline-стиль на шве наблюдается напрямую — файлы
    // реализации ниже публичного шва тест не читает. Шов проверяет обе
    // половины контракта: renderFrame ставит ячейку посещённой вершины
    // в координату вершины снимка — ту же точку graphPt, где сходятся
    // концы рёбер SVG, — и пишет сохраняющий центр transform. Уехавший
    // центр виден на шве как неверный transform либо как отрыв: якорь
    // ячейки не совпадает с координатой вершины, конец ребра уходит
    // мимо якоря.
    const snap: GraphSnapshot = {
      ...startSnapshot(),
      active: 0,
      path: [0],
      visited: [
        { vertex: 0, position: 1 },
        { vertex: 1, position: 2 },
        { vertex: 3, position: 3 },
      ],
    };
    // Зеркало render.ts (graphNodeScale): активная 1.1 старше посещённой 1.05.
    const scaleOf = (id: number) =>
      snap.active === id
        ? GRAPH_NODE_ACTIVE_SCALE
        : snap.visited.some((item) => item.vertex === id)
          ? GRAPH_NODE_VISITED_SCALE
          : 1;
    const { containerEl } = renderToDOM(graphFrame(snap));
    for (const v of snap.vertices) {
      const cell = vertexCell(containerEl, v.id) as HTMLDivElement;
      // Ячейка — в координате вершины снимка независимо от посещённости:
      // рендер не смещает якорь и не компенсирует сдвиг подгонкой рёбер.
      expect(parseFloat(cell.style.left)).toBe(canvasPt(v.x));
      expect(parseFloat(cell.style.top)).toBe(canvasPt(v.y));
      // Центрирование с масштабом состояния — в самом DOM-выводе:
      // активная вершина 0 — ×1.1, посещённые 1 и 3 — ×1.05,
      // непосещённая 2 — ×1, у всех сохранён translate-центр.
      expect(cell.style.transform).toBe(nodeTransform(scaleOf(v.id)));
    }
    // Концы рёбер сходятся в якоря ячеек посещённых вершин (undirected-линия
    // идёт center-to-center): ячейка и ребро делят одну точку — при
    // сохраняющем центр transform посещённая вершина стоит ровно на своём
    // ребре.
    for (const e of snap.edges) {
      const line = containerEl.querySelector(`line.graph-edge[data-edge='${e.from}-${e.to}']`);
      const from = snap.vertices[e.from];
      const to = snap.vertices[e.to];
      expect(line?.getAttribute("x1")).toBe(String(canvasPt(from.x)));
      expect(line?.getAttribute("y1")).toBe(String(canvasPt(from.y)));
      expect(line?.getAttribute("x2")).toBe(String(canvasPt(to.x)));
      expect(line?.getAttribute("y2")).toBe(String(canvasPt(to.y)));
    }
  });

  it("масштаб состояния — в inline transform ячейки: активная старше посещённой (regression)", () => {
    // Масштаб ячейки вершины выбирается по состоянию кадра и пишется
    // rendererом в inline transform каждой ячейки — публичный DOM-вывод,
    // наблюдаемый на шве без чтения style.css: inline сильнее любого
    // правила каскада, поэтому регресс style.css (например, generic
    // .cell.visited со своим scale(1.05)) не может ни сместить центр
    // (translate в той же строке), ни подменить масштаб подсветки.
    // Precedence: активная ×1.1 старше посещённой ×1.05, прочие ×1.
    const both = renderToDOM(
      graphFrame({
        ...startSnapshot(),
        active: 1,
        path: [0, 1],
        visited: [
          { vertex: 0, position: 1 },
          { vertex: 1, position: 2 },
        ],
      }),
    );
    // Непосещённая вершина: центр без увеличения.
    expect(vertexCell(both.containerEl, 2)?.style.transform).toBe(nodeTransform(1));
    // Посещённая и не активная: центр + ×1.05.
    expect(vertexCell(both.containerEl, 0)?.style.transform).toBe(
      nodeTransform(GRAPH_NODE_VISITED_SCALE),
    );
    // Активная и посещённая: ×1.1 старше ×1.05 — центр сохранён.
    expect(vertexCell(both.containerEl, 1)?.style.transform).toBe(
      nodeTransform(GRAPH_NODE_ACTIVE_SCALE),
    );

    // Только активная (посещения ещё нет): тот же масштаб ×1.1.
    const activeOnly = renderToDOM(
      graphFrame({ ...startSnapshot(), active: 2, path: [2] }),
    );
    expect(vertexCell(activeOnly.containerEl, 2)?.style.transform).toBe(
      nodeTransform(GRAPH_NODE_ACTIVE_SCALE),
    );
    // Соседняя непосещённая — без увеличения.
    expect(vertexCell(activeOnly.containerEl, 3)?.style.transform).toBe(nodeTransform(1));
  });

  it("перерисовывает снимок целиком: подсветки не переживают кадр", () => {
    const first = renderToDOM(
      graphFrame({
        ...startSnapshot(),
        active: 1,
        path: [0, 1],
        visited: [{ vertex: 0, position: 1 }],
      }),
    );
    expect(first.containerEl.querySelectorAll(".graph-node.active")).toHaveLength(1);
    const replaced = renderFrame(
      graphFrame(startSnapshot(), "исходное состояние заново"),
      first.explanationEl,
      first.containerEl,
    );
    expect(replaced).toBe(true);
    expect(first.containerEl.querySelectorAll(".graph-node.active")).toHaveLength(0);
    expect(first.containerEl.querySelectorAll(".graph-node.visited")).toHaveLength(0);
    expect(vertexCell(first.containerEl, 0)).not.toBeNull(); // топология на месте
  });

  it("итог Run рисуется строкой с data-result, пустой итог — нет", () => {
    const cycles = renderToDOM(graphFrame(cyclesEmptySnapshot()));
    const result = cycles.containerEl.querySelector(".graph-result");
    expect(result?.textContent).toBe("Результат: циклов нет");
    expect(result?.getAttribute("data-result")).toBe("циклов нет");

    const dfs = renderToDOM(graphFrame(startSnapshot()));
    expect(dfs.containerEl.querySelector(".graph-result")).toBeNull();
  });

  it("кадр cycles на пустом графе не показывает несуществующий старт", () => {
    // Снимок cycles на пустом графе несёт start = -1 (старта нет): строка
    // режима не должна показывать вводящее в заблуждение «старт: -1».
    const { containerEl } = renderToDOM(graphFrame(cyclesEmptySnapshot()));
    const mode = containerEl.querySelector(".graph-mode")?.textContent ?? "";
    expect(mode).toContain("Режим: cycles");
    expect(mode).not.toContain("старт");
  });
});

describe("isGraphFrame: состояние BFS", () => {
  it("принимает bfs-кадр с очередью, расстояниями и целью", () => {
    expect(
      isGraphFrame(
        graphFrame(
          bfsStartSnapshot({
            active: 0,
            queue: [1, 2],
            dist: [0, 1, 1, -1],
            visited: [
              { vertex: 0, position: 1 },
              { vertex: 1, position: 2 },
              { vertex: 2, position: 3 },
            ],
            operation: "в очередь 2",
          }),
        ),
      ),
    ).toBe(true);
    // Финальный кадр с восстановленным путём и итогом.
    expect(
      isGraphFrame(
        graphFrame(
          bfsStartSnapshot({
            path: [0, 1, 3],
            dist: [0, 1, 1, 2],
            result: "кратчайший путь до 3: 0 → 1 → 3 (длина 2)",
          }),
        ),
      ),
    ).toBe(true);
  });

  it("отвергает битые queue/dist/target", () => {
    // dist не по числу вершин в bfs.
    expect(isGraphFrame(graphFrame(bfsStartSnapshot({ dist: [0, 1] })))).toBe(false);
    // Расстояние меньше -1.
    expect(isGraphFrame(graphFrame(bfsStartSnapshot({ dist: [0, -2, -1, -1] })))).toBe(false);
    // Повтор вершины в очереди.
    expect(isGraphFrame(graphFrame(bfsStartSnapshot({ queue: [1, 1] })))).toBe(false);
    // Ссылка на несуществующую вершину в очереди.
    expect(isGraphFrame(graphFrame(bfsStartSnapshot({ queue: [9] })))).toBe(false);
    // Цель вне диапазона.
    expect(isGraphFrame(graphFrame(bfsStartSnapshot({ target: 9 })))).toBe(false);
    // queue/dist/target вне bfs — контракт пустых полей.
    expect(isGraphFrame(graphFrame(startSnapshot({ queue: [1] })))).toBe(false);
    expect(isGraphFrame(graphFrame(startSnapshot({ dist: [0, -1, -1, -1] })))).toBe(false);
    expect(isGraphFrame(graphFrame(startSnapshot({ target: 2 })))).toBe(false);
  });
});

describe("renderFrame: шаги BFS", () => {
  it("рисует очередь и расстояния, цель — в строке режима", () => {
    const { containerEl } = renderToDOM(
      graphFrame(
        bfsStartSnapshot({
          active: 0,
          queue: [1, 2],
          dist: [0, 1, 1, -1],
          visited: [
            { vertex: 0, position: 1 },
            { vertex: 1, position: 2 },
            { vertex: 2, position: 3 },
          ],
          operation: "в очередь 2",
        }),
      ),
    );
    expect(containerEl.querySelector(".graph-queue")?.textContent).toBe("Очередь: 1 → 2");
    const items = containerEl.querySelectorAll(".graph-dist-item");
    expect(items).toHaveLength(4);
    expect(items[0].getAttribute("data-dist")).toBe("0");
    expect(items[3].getAttribute("data-dist")).toBe("-1");
    expect(items[3].textContent).toBe("3: -1");
    // Расстояние дублируется на ячейке вершины.
    expect(vertexCell(containerEl, 1)?.dataset.dist).toBe("1");
    expect(vertexCell(containerEl, 3)?.dataset.dist).toBe("-1");
    expect(containerEl.querySelector(".graph-mode")?.textContent).toContain("цель: 3");
  });

  it("пустая очередь подписана явно; bfs без цели не показывает цель", () => {
    const { containerEl } = renderToDOM(graphFrame(bfsStartSnapshot({ target: -1 })));
    expect(containerEl.querySelector(".graph-queue")?.textContent).toBe("Очередь: пуста");
    expect(containerEl.querySelector(".graph-mode")?.textContent).not.toContain("цель");
  });

  it("финальный кадр: кратчайший путь строкой и подсветкой on-path, итог — data-result", () => {
    const { containerEl } = renderToDOM(
      graphFrame(
        bfsStartSnapshot({
          path: [0, 1, 3],
          dist: [0, 1, 1, 2],
          visited: [
            { vertex: 0, position: 1 },
            { vertex: 1, position: 2 },
            { vertex: 2, position: 3 },
            { vertex: 3, position: 4 },
          ],
          operation: "кратчайший путь",
          result: "кратчайший путь до 3: 0 → 1 → 3 (длина 2)",
        }),
      ),
    );
    expect(containerEl.querySelector(".graph-path")?.textContent).toBe("Кратчайший путь: 0 → 1 → 3");
    expect(vertexCell(containerEl, 0)?.classList.contains("on-path")).toBe(true);
    expect(vertexCell(containerEl, 1)?.classList.contains("on-path")).toBe(true);
    expect(vertexCell(containerEl, 3)?.classList.contains("on-path")).toBe(true);
    expect(vertexCell(containerEl, 2)?.classList.contains("on-path")).toBe(false);
    expect(containerEl.querySelector(".graph-result")?.getAttribute("data-result")).toBe(
      "кратчайший путь до 3: 0 → 1 → 3 (длина 2)",
    );
  });

  it("недостижимая цель: итог «пути нет» без строки пути", () => {
    const { containerEl } = renderToDOM(
      graphFrame(
        bfsStartSnapshot({
          dist: [0, 1, 1, -1],
          visited: [
            { vertex: 0, position: 1 },
            { vertex: 1, position: 2 },
            { vertex: 2, position: 3 },
          ],
          operation: "итог",
          result: "пути нет: вершина 3 недостижима из 0",
        }),
      ),
    );
    expect(containerEl.querySelector(".graph-result")?.textContent).toBe(
      "Результат: пути нет: вершина 3 недостижима из 0",
    );
    expect(containerEl.querySelector(".graph-path")).toBeNull();
  });

  it("подпись проверки ребра зависит от режима: bfs — постановка в очередь", () => {
    const bfs = renderToDOM(
      graphFrame({ ...bfsStartSnapshot(), edgeCheck: { from: 0, to: 1, state: "discover" } }),
    );
    expect(bfs.containerEl.querySelector(".graph-edge-check")?.textContent).toBe(
      "Проверка ребра: 0→1 — вершина не посещена — ставим в очередь",
    );
    const dfs = renderToDOM(
      graphFrame({ ...startSnapshot(), edgeCheck: { from: 0, to: 1, state: "discover" } }),
    );
    expect(dfs.containerEl.querySelector(".graph-edge-check")?.textContent).toBe(
      "Проверка ребра: 0→1 — вершина не посещена — углубляемся",
    );
  });

  it("dfs-кадр не рисует очередь и расстояния", () => {
    const { containerEl } = renderToDOM(graphFrame(startSnapshot()));
    expect(containerEl.querySelector(".graph-queue")).toBeNull();
    expect(containerEl.querySelector(".graph-dist")).toBeNull();
    expect(containerEl.querySelector(".graph-path")).toBeNull();
    expect(vertexCell(containerEl, 0)?.dataset.dist).toBeUndefined();
  });
});

describe("renderFrame: режим cycles", () => {
  it("рисует раскраску вершин: data-color и класс на каждой ячейке", () => {
    const { containerEl } = renderToDOM(
      graphFrame(
        cyclesSnapshot({
          directed: true,
          colors: ["gray", "black", "white", "gray"],
          active: 3,
          path: [0, 3],
          operation: "вход в 3",
        }),
      ),
    );
    expect(vertexCell(containerEl, 0)?.dataset.color).toBe("gray");
    expect(vertexCell(containerEl, 0)?.classList.contains("color-gray")).toBe(true);
    expect(vertexCell(containerEl, 1)?.dataset.color).toBe("black");
    expect(vertexCell(containerEl, 1)?.classList.contains("color-black")).toBe(true);
    expect(vertexCell(containerEl, 2)?.dataset.color).toBe("white");
    expect(vertexCell(containerEl, 2)?.classList.contains("color-white")).toBe(true);
    expect(vertexCell(containerEl, 3)?.classList.contains("active")).toBe(true);
    // Вершины на пути рекурсии подсвечены on-path — путь cycles тоже виден.
    expect(vertexCell(containerEl, 0)?.classList.contains("on-path")).toBe(true);
    expect(vertexCell(containerEl, 3)?.classList.contains("on-path")).toBe(true);
    expect(containerEl.querySelector(".graph-color-legend")?.textContent).toContain(
      "серый — на пути рекурсии",
    );
    // Старта в cycles нет — строка режима его не показывает.
    expect(containerEl.querySelector(".graph-mode")?.textContent).not.toContain("старт");
  });

  it("unknown — заметная диагностика: класс ячейки и отдельная подпись", () => {
    const { containerEl } = renderToDOM(
      graphFrame(cyclesSnapshot({ colors: ["white", "unknown", "gray", "black"] })),
    );
    // Ячейка получает тот же data-color/класс, что и обычные цвета, но
    // класс color-unknown оформлен отдельно (красная пунктирная рамка).
    expect(vertexCell(containerEl, 1)?.dataset.color).toBe("unknown");
    expect(vertexCell(containerEl, 1)?.classList.contains("color-unknown")).toBe(true);
    // Отдельная русская подпись рядом с обычной легендой.
    expect(containerEl.querySelector(".graph-color-unknown")?.textContent).toBe(
      "Неизвестный цвет вершины — диагностическая ошибка данных.",
    );
    expect(containerEl.querySelector(".graph-color-legend")?.textContent).toContain(
      "белая — не посещена",
    );
  });

  it("unknown на активной вершине сохраняет диагностический вид (каскад)", () => {
    // Регресс каскада: .graph-node.active имеет ту же специфичность, что
    // .graph-node.color-unknown, и стоит ниже в style.css — из-за этого
    // активная вершина выглядела как рабочее состояние и ошибка данных
    // маскировалась. Живой style.css кладём в DOM теста и читаем вычисленные
    // стили ячейки, а не только классы.
    const style = document.createElement("style");
    style.textContent = readFileSync(
      join(dirname(fileURLToPath(import.meta.url)), "../src/style.css"),
      "utf8",
    );
    document.head.appendChild(style);
    // Хост в документе: getComputedStyle осмыслен только на подключённом узле.
    const host = document.createElement("div");
    document.body.appendChild(host);
    try {
      const { containerEl } = renderToDOM(
        graphFrame(
          cyclesSnapshot({ colors: ["white", "unknown", "gray", "black"], active: 1 }),
        ),
      );
      host.appendChild(containerEl);
      const cell = vertexCell(containerEl, 1);
      if (cell === null) throw new Error("вершина 1 не отрисована");
      expect(cell.classList.contains("active")).toBe(true);
      expect(cell.classList.contains("color-unknown")).toBe(true);
      const computed = getComputedStyle(cell);
      // Красный пунктир и светлый красный фон — диагностика, а не active.
      expect(computed.borderTopStyle).toBe("dashed");
      expect(computed.borderTopColor).toBe("rgb(220, 38, 38)");
      expect(computed.backgroundColor).toBe("rgb(254, 226, 226)");
      // Тёмный текст вместо белого из .active — контраст на светлом фоне.
      expect(computed.color).toBe("rgb(127, 29, 29)");

      // Контроль каскада: у обычной активной вершины стиль active не сломан.
      const known = renderToDOM(
        graphFrame(cyclesSnapshot({ colors: ["white", "gray", "black", "black"], active: 1 })),
      );
      host.appendChild(known.containerEl);
      const knownCell = vertexCell(known.containerEl, 1);
      if (knownCell === null) throw new Error("вершина 1 не отрисована");
      expect(knownCell.classList.contains("color-unknown")).toBe(false);
      expect(getComputedStyle(knownCell).borderTopColor).toBe("rgb(180, 83, 9)");
    } finally {
      style.remove();
      host.remove();
    }
  });

  it("без unknown диагностической подписи нет", () => {
    const { containerEl } = renderToDOM(
      graphFrame(cyclesSnapshot({ colors: ["white", "gray", "black", "black"] })),
    );
    expect(containerEl.querySelector(".graph-color-unknown")).toBeNull();
  });

  it("финальный кадр: свидетель подсвечен, ориентация та же, что у проверки", () => {
    const snap = cyclesSnapshot({
      colors: ["black", "black", "black", "black"],
      edgeCheck: { from: 2, to: 0, state: "cycle" },
      witness: { from: 2, to: 0 },
      operation: "цикл найден",
      result: "цикл: ребро 2→0",
    });
    const { containerEl } = renderToDOM(graphFrame(snap));

    const witnessLine = containerEl.querySelector("line.graph-edge[data-edge='0-2']");
    expect(witnessLine?.classList.contains("witness")).toBe(true);
    expect(witnessLine?.getAttribute("data-witness")).toBe("true");
    // Проверяемое ребро 2→0 для undirected — то же ребро ввода 0→2.
    expect(witnessLine?.classList.contains("active")).toBe(true);
    expect(witnessLine?.getAttribute("data-state")).toBe("cycle");

    expect(containerEl.querySelector(".graph-witness")?.textContent).toBe(
      "Цикличное ребро: 2→0",
    );
    expect(containerEl.querySelector(".graph-witness")?.getAttribute("data-from")).toBe("2");
    expect(containerEl.querySelector(".graph-result")?.getAttribute("data-result")).toBe(
      "цикл: ребро 2→0",
    );
    expect(containerEl.querySelector(".graph-edge-check")?.textContent).toBe(
      "Проверка ребра: 2→0 — вершина посещена и не родитель — цикл",
    );
  });

  it("нет цикла: итог «циклов нет» без свидетеля; ребро к родителю — не цикл", () => {
    const snap = cyclesSnapshot({
      colors: ["black", "black", "white", "white"],
      edgeCheck: { from: 1, to: 0, state: "parent" },
      operation: "ребро 1→0",
      result: "циклов нет",
    });
    const { containerEl } = renderToDOM(graphFrame(snap));
    expect(containerEl.querySelector(".graph-witness")).toBeNull();
    expect(containerEl.querySelector(".graph-result")?.textContent).toBe(
      "Результат: циклов нет",
    );
    expect(containerEl.querySelector(".graph-edge-check")?.textContent).toBe(
      "Проверка ребра: 1→0 — родитель — не цикл",
    );
    // Нет ребра-свидетеля: ни одна линия не помечена witness.
    expect(containerEl.querySelectorAll(".graph-edge.witness")).toHaveLength(0);
  });

  it("directed-свидетель подсвечивается в своей ориентации, обратное ребро — cycle", () => {
    const snap: GraphSnapshot = {
      ...startSnapshot({
        mode: "cycles",
        directed: true,
        start: -1,
        colors: ["black", "black", "black"],
        vertices: circlePositions(3),
        edges: [
          { from: 0, to: 1 },
          { from: 1, to: 2 },
          { from: 2, to: 0 },
        ],
        adjacencyList: [[1], [2], [0]],
        matrix: [
          [0, 1, 0],
          [0, 0, 1],
          [1, 0, 0],
        ],
      }),
      edgeCheck: { from: 2, to: 0, state: "cycle" },
      witness: { from: 2, to: 0 },
      operation: "цикл найден",
      result: "цикл: ребро 2→0",
    };
    const { containerEl } = renderToDOM(graphFrame(snap));
    // Свидетель 2→0 — направленное ребро ввода: подсвечено именно оно,
    // а противоположного ребра 0→2 в графе нет.
    const witnessLine = containerEl.querySelector("line.graph-edge[data-edge='2-0']");
    expect(witnessLine?.classList.contains("witness")).toBe(true);
    expect(witnessLine?.classList.contains("active")).toBe(true);
    expect(witnessLine?.getAttribute("data-state")).toBe("cycle");
    expect(containerEl.querySelector(".graph-edge-check")?.textContent).toBe(
      "Проверка ребра: 2→0 — обратное ребро в серую вершину — цикл",
    );
    expect(containerEl.querySelector(".graph-witness")?.textContent).toBe(
      "Цикличное ребро: 2→0",
    );
  });
});

describe("renderFrame: геометрия холста", () => {
  it("координаты рёбер совпадают с позициями ячеек вершин (общий transform)", () => {
    const snap = startSnapshot();
    const { containerEl } = renderToDOM(graphFrame(snap));
    // Общий transform единичной окружности → координаты холста: и атрибуты
    // line, и проценты ячеек считаются одной формулой graphPt (поля 16..84).
    for (const e of snap.edges) {
      const line = containerEl.querySelector(`line.graph-edge[data-edge='${e.from}-${e.to}']`);
      const from = snap.vertices[e.from];
      const to = snap.vertices[e.to];
      expect(line?.getAttribute("x1")).toBe(String(canvasPt(from.x)));
      expect(line?.getAttribute("y1")).toBe(String(canvasPt(from.y)));
      expect(line?.getAttribute("x2")).toBe(String(canvasPt(to.x)));
      expect(line?.getAttribute("y2")).toBe(String(canvasPt(to.y)));
    }
    for (const v of snap.vertices) {
      const cell = vertexCell(containerEl, v.id) as HTMLDivElement;
      expect(cell.style.left).toBe(`${canvasPt(v.x)}%`);
      expect(cell.style.top).toBe(`${canvasPt(v.y)}%`);
    }
    // Толщина обводки — экранная: viewBox растягивается на холст,
    // non-scaling-stroke держит ширину в экранных пикселях.
    expect(containerEl.querySelector("line.graph-edge")?.getAttribute("vector-effect")).toBe(
      "non-scaling-stroke",
    );
  });

  it("ячейки вершин не обрезаются краем холста на карточных вершинах", () => {
    // n=4 — все вершины на кардинальных направлениях: раньше вершина 0
    // стояла на самой границе viewBox, и её 36px ячейка вылезала за холст.
    // Теперь центр ячейки отстоит от каждой границы минимум на её радиус.
    const snap = startSnapshot({ vertices: circlePositions(4) });
    const { containerEl } = renderToDOM(graphFrame(snap));
    for (const v of snap.vertices) {
      const cell = vertexCell(containerEl, v.id) as HTMLDivElement;
      const left = parseFloat(cell.style.left);
      const top = parseFloat(cell.style.top);
      expect(left).toBeGreaterThanOrEqual(GRAPH_NODE_HALF_SIDE);
      expect(left).toBeLessThanOrEqual(100 - GRAPH_NODE_HALF_SIDE);
      expect(top).toBeGreaterThanOrEqual(GRAPH_NODE_HALF_SIDE);
      expect(top).toBeLessThanOrEqual(100 - GRAPH_NODE_HALF_SIDE);
    }
  });

  it("петля рисуется явной дугой снаружи вершины, а не нулевой линией", () => {
    const snap = startSnapshot({
      vertices: circlePositions(4),
      edges: [{ from: 1, to: 1 }],
      adjacencyList: [[], [1], [], []],
      matrix: [
        [0, 0, 0, 0],
        [0, 1, 0, 0],
        [0, 0, 0, 0],
        [0, 0, 0, 0],
      ],
    });
    const { containerEl } = renderToDOM(graphFrame(snap));
    const loop = containerEl.querySelector("path.graph-edge[data-edge='1-1']");
    expect(loop).not.toBeNull();
    // Нулевой линии петли нет, дуга несёт непустую геометрию.
    expect(containerEl.querySelector("line.graph-edge[data-edge='1-1']")).toBeNull();
    const d = loop?.getAttribute("d") ?? "";
    expect(d.length).toBeGreaterThan(0);
    expect(d).toMatch(/^M /);
    // Undirected-петля без стрелки.
    expect(loop?.getAttribute("marker-end")).toBeNull();
    // Подсветка шага работает на петле, как на обычном ребре.
    const checked = renderToDOM(
      graphFrame({ ...snap, edgeCheck: { from: 1, to: 1, state: "skip" } }),
    );
    expect(checked.containerEl.querySelector("path.graph-edge[data-edge='1-1']")?.classList.contains("active")).toBe(
      true,
    );
  });

  it("петля на карточных вершинах не выходит за viewBox (regression: обрезка петли)", () => {
    // n=4 — все вершины на кардинальных направлениях единичной окружности:
    // раньше дуга петли целиком лежала за пределами viewBox 0..100 (у вершины
    // 0 наверху — на y ≈ -18..-11) и обрезалась невидимой. Проверяем не
    // существование path-элемента, а фактическую геометрию: bbox дуги —
    // как её рисует браузер — внутри viewBox, с запасом до края.
    const snap = startSnapshot({
      vertices: circlePositions(4),
      edges: [
        { from: 0, to: 0 },
        { from: 1, to: 1 },
        { from: 2, to: 2 },
        { from: 3, to: 3 },
      ],
      adjacencyList: [[0], [1], [2], [3]],
      matrix: [
        [1, 0, 0, 0],
        [0, 1, 0, 0],
        [0, 0, 1, 0],
        [0, 0, 0, 1],
      ],
    });
    const { containerEl } = renderToDOM(graphFrame(snap));
    for (let id = 0; id < 4; id++) {
      const loop = containerEl.querySelector(`path.graph-edge[data-edge='${id}-${id}']`);
      expect(loop).not.toBeNull();
      const [x0, y0, x1, y1] = arcBBox(loop?.getAttribute("d") ?? "");
      expect(x0).toBeGreaterThanOrEqual(0);
      expect(y0).toBeGreaterThanOrEqual(0);
      expect(x1).toBeLessThanOrEqual(100);
      expect(y1).toBeLessThanOrEqual(100);
      // Петля — снаружи вершины: дуга выходит за пределы ячейки вершины.
      const v = snap.vertices[id];
      const [vx, vy] = [canvasPt(v.x), canvasPt(v.y)];
      const farthest = Math.max(
        Math.hypot(x0 - vx, y0 - vy),
        Math.hypot(x1 - vx, y0 - vy),
        Math.hypot(x0 - vx, y1 - vy),
        Math.hypot(x1 - vx, y1 - vy),
      );
      expect(farthest).toBeGreaterThan(GRAPH_NODE_HALF_SIDE);
      // Внешняя точка «пузыря» — центр дуги минус/плюс радиус по направлению
      // от центра холста — обязана попасть в bbox. Для карточных вершин это
      // направление осевое: экстремум — точная координата (вершина 0
      // наверху: y = canvasPt(-1) − offset − radius = 1). Нормализация углов
      // в arcBBox раньше теряла такой экстремум (разность углов «через
      // ноль» превышала 2π), bbox получался обрезанным и клип петли краем
      // холста оставался бы незаметенным.
      const LOOP_OFFSET = 10; // зеркала render.ts (graphSelfLoopPath)
      const LOOP_RADIUS = 5;
      const outward = LOOP_OFFSET + LOOP_RADIUS;
      if (id === 0) expect(y0).toBeCloseTo(canvasPt(-1) - outward, 6);
      if (id === 1) expect(x1).toBeCloseTo(canvasPt(1) + outward, 6);
      if (id === 2) expect(y1).toBeCloseTo(canvasPt(1) + outward, 6);
      if (id === 3) expect(x0).toBeCloseTo(canvasPt(-1) - outward, 6);
    }
  });

  it("directed-петля несёт стрелку; обычные рёбра — линии", () => {
    const snap = startSnapshot({
      directed: true,
      vertices: circlePositions(2),
      edges: [
        { from: 0, to: 1 },
        { from: 1, to: 1 },
      ],
      adjacencyList: [[1], [1]],
      matrix: [
        [0, 1],
        [0, 1],
      ],
    });
    const { containerEl } = renderToDOM(graphFrame(snap));
    expect(containerEl.querySelectorAll("line.graph-edge")).toHaveLength(1);
    const loop = containerEl.querySelector("path.graph-edge[data-edge='1-1']");
    expect(loop?.getAttribute("marker-end")).toBe("url(#graph-arrow)");
  });

  /** Плотный граф на максимуме визуального диапазона: 20 вершин и ровно
   * 100 рёбер — все простые хорды-дуги длин 1..5 по круговой раскладке
   * (валидный простой граф: без дубликатов, в пределах лимита рёбер). */
  function denseSnapshot20(): GraphSnapshot {
    const n = MAX_GRAPH_VERTICES;
    const edges: GraphSnapshot["edges"] = [];
    const adjacencyList: number[][] = Array.from({ length: n }, () => []);
    const matrix = Array.from({ length: n }, () => Array<number>(n).fill(0));
    for (let k = 1; k <= 5; k++) {
      for (let i = 0; i < n; i++) {
        const to = (i + k) % n;
        edges.push({ from: i, to });
        adjacencyList[i].push(to);
        matrix[i][to] = 1;
      }
    }
    for (const row of adjacencyList) row.sort((a, b) => a - b);
    return startSnapshot({ vertices: circlePositions(n), edges, adjacencyList, matrix });
  }

  /**
   * Параметрический интервал t ∈ [0, 1] отрезка a→b внутри квадрата
   * с центром (cx, cy) и полустороной half — пересечение «плит» по двум
   * осям (алгоритм Лианга — Барски). null — отрезок квадрат не пересекает.
   */
  function segmentInSquareInterval(
    a: [number, number],
    b: [number, number],
    cx: number,
    cy: number,
    half: number,
  ): [number, number] | null {
    let lo = 0;
    let hi = 1;
    for (let d = 0; d < 2; d++) {
      const from = d === 0 ? a[0] : a[1];
      const to = d === 0 ? b[0] : b[1];
      const dd = to - from;
      if (Math.abs(dd) < 1e-12) {
        if (Math.abs(from - (d === 0 ? cx : cy)) > half) return null;
        continue;
      }
      const c = d === 0 ? cx : cy;
      let t0 = (c - half - from) / dd;
      let t1 = (c + half - from) / dd;
      if (t0 > t1) [t0, t1] = [t1, t0];
      lo = Math.max(lo, t0);
      hi = Math.min(hi, t1);
    }
    return hi > lo ? [lo, hi] : null;
  }

  it("плотный граф на максимуме (20 вершин, 100 рёбер): рёбра не тонут под ячейками (regression)", () => {
    // Ячейка — квадрат со стороной 6.4% холста (полусторона 3.2 единицы
    // viewBox, зеркало style.css .graph-node). Раньше сторона была 8.6%
    // (полусторона 4.3): по диагональным хордам соседних вершин (n=20:
    // рёбра 2–3, 7–8, … идут ровно под 45°) полудиагонали ячеек
    // (4.3·√2 ≈ 6.08) в сумме перекрывали хорду 10.64 — ячейки налегали
    // друг на друга и прятали ребро целиком. Проверяем против квадратов
    // ячеек и реальной геометрии холста (viewBox 0..100, поля 16): у каждой
    // соседней пары ячеек есть зазор хотя бы по одной оси, а у каждого
    // ребра — видимый промежуток вне всех ячеек вершин не меньше 1 единицы
    // viewBox (≈4.2px при максимальной ширине холста 420px в style.css,
    // ≈2.8px на узком экране 280px — видно на обеих ширинах).
    const snap = denseSnapshot20();
    expect(snap.edges).toHaveLength(MAX_GRAPH_EDGES);
    const { containerEl } = renderToDOM(graphFrame(snap));

    const centers = new Map<number, [number, number]>();
    for (const v of snap.vertices) {
      const cell = vertexCell(containerEl, v.id) as HTMLDivElement;
      centers.set(v.id, [parseFloat(cell.style.left), parseFloat(cell.style.top)]);
    }
    const halfOf = (id: number) =>
      GRAPH_NODE_HALF_SIDE * (snap.active === id ? GRAPH_NODE_ACTIVE_SCALE : 1);

    // Ячейки соседних вершин не перекрываются: квадраты налегают друг на
    // друга только при совпадении ОБЕИХ координатных проекций — паре
    // достаточно зазора хотя бы по одной оси.
    for (let i = 0; i < MAX_GRAPH_VERTICES - 1; i++) {
      const [ax, ay] = centers.get(i) as [number, number];
      const [bx, by] = centers.get(i + 1) as [number, number];
      const gap = Math.max(Math.abs(ax - bx), Math.abs(ay - by)) - 2 * GRAPH_NODE_HALF_SIDE;
      expect(gap).toBeGreaterThanOrEqual(0);
    }

    // У каждого ребра есть видимый промежуток: доля длины линии вне всех
    // 20 квадратов ячеек — не меньше 1 единицы viewBox.
    for (const e of snap.edges) {
      const a = centers.get(e.from) as [number, number];
      const b = centers.get(e.to) as [number, number];
      const line = containerEl.querySelector(`line.graph-edge[data-edge='${e.from}-${e.to}']`);
      expect(line).not.toBeNull();
      // Линия рендерится между центрами ячеек — совпадает с хордой.
      expect(Number(line?.getAttribute("x1"))).toBeCloseTo(a[0], 9);
      expect(Number(line?.getAttribute("y1"))).toBeCloseTo(a[1], 9);
      expect(Number(line?.getAttribute("x2"))).toBeCloseTo(b[0], 9);
      expect(Number(line?.getAttribute("y2"))).toBeCloseTo(b[1], 9);
      const length = Math.hypot(b[0] - a[0], b[1] - a[1]);
      const intervals: [number, number][] = [];
      for (const v of snap.vertices) {
        const [cx, cy] = centers.get(v.id) as [number, number];
        const inside = segmentInSquareInterval(a, b, cx, cy, halfOf(v.id));
        if (inside !== null) intervals.push(inside);
      }
      intervals.sort((p, q) => p[0] - q[0]);
      let covered = 0;
      let cursor = -1;
      let cursorHi = -1;
      for (const [lo, hi] of intervals) {
        if (lo > cursorHi) {
          if (cursorHi > cursor) covered += cursorHi - cursor;
          cursor = lo;
          cursorHi = hi;
        } else {
          cursorHi = Math.max(cursorHi, hi);
        }
      }
      if (cursorHi > cursor) covered += cursorHi - cursor;
      const visible = length * (1 - covered);
      expect(visible).toBeGreaterThanOrEqual(1);
    }
  });

  it("плотный directed-граф: остриё диагонального ребра видно в зазоре между ячейками", () => {
    // На максимуме (20 вершин) зазор между соседними ячейками мал — стрелка
    // диагонального ребра 2→3 (ровно 45°) обязана торчать в нём: остриё
    // вне квадрата обеих ячеек — и цели, и источника, включая кадр с
    // активной целью (ячейка цели разрастается ×1.1).
    const base = denseSnapshot20();
    const directedSnap: GraphSnapshot = { ...base, directed: true };
    const renderAndCheck = (snapshot: GraphSnapshot) => {
      const { containerEl } = renderToDOM(graphFrame(snapshot));
      const line = containerEl.querySelector("line.graph-edge[data-edge='2-3']");
      expect(line).not.toBeNull();
      const [x2, y2] = [Number(line?.getAttribute("x2")), Number(line?.getAttribute("y2"))];
      const squareMargin = (id: number, px: number, py: number) => {
        const cell = vertexCell(containerEl, id) as HTMLDivElement;
        const half = GRAPH_NODE_HALF_SIDE * (snapshot.active === id ? GRAPH_NODE_ACTIVE_SCALE : 1);
        return (
          Math.max(Math.abs(px - parseFloat(cell.style.left)), Math.abs(py - parseFloat(cell.style.top))) -
          half
        );
      };
      // Остриё — на границе квадрата цели или снаружи, и не внутри
      // квадрата источника.
      expect(squareMargin(3, x2, y2)).toBeGreaterThanOrEqual(-1e-9);
      expect(squareMargin(2, x2, y2)).toBeGreaterThan(0);
    };
    renderAndCheck(directedSnap);
    renderAndCheck({
      ...directedSnap,
      active: 3,
      path: [2, 3],
      visited: [{ vertex: 2, position: 1 }],
    });
  });
});
