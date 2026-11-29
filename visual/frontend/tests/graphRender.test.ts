// Тест шва фронта (docs/SPEC.md): рендер кадров kind="graph" — снимки
// зеркалят серверные кадры (visual/render/graph.go): круговая раскладка,
// рёбра с проверяемым ребром шага, путь рекурсии, посещённые вершины
// с порядком, оба представления (список и матрица смежности), изолированные
// вершины и граф без рёбер. DOM ниже публичного renderer-интерфейса
// не проверяем.
import { describe, expect, it } from "vitest";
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

/** Радиус ячейки вершины в процентах холста — зеркало style.css (.graph-node:
 * диаметр 8.6%) и render.ts (GRAPH_NODE_RADIUS = 4.3 единицы viewBox). */
const GRAPH_NODE_RADIUS = 4.3;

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
  const covers = (a: number) => {
    let diff = (a - a1) * (sweep === 1 ? 1 : -1);
    while (diff < 0) diff += 2 * Math.PI;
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
    visited: [],
    edgeCheck: null,
    operation: "",
    result: "",
    ...overrides,
  };
}

/** Кадр cycles на пустом графе (зеркало render.GraphCyclesEmptyRun):
 * старта нет (-1), топология честно пуста, итог — «циклов нет». */
function cyclesEmptySnapshot(overrides: Partial<GraphSnapshot> = {}): GraphSnapshot {
  return {
    mode: "cycles",
    directed: true,
    start: -1,
    vertices: [],
    edges: [],
    adjacencyList: [],
    matrix: [],
    active: -1,
    path: [],
    visited: [],
    edgeCheck: null,
    operation: "",
    result: "циклов нет",
    ...overrides,
  };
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

  it("принимает кадр cycles на пустом графе: start -1 и итог", () => {
    expect(isGraphFrame(graphFrame(cyclesEmptySnapshot()))).toBe(true);
    // На непустом графе start -1 не имеет смысла: у dfs/bfs старт обязан
    // существовать, поэтому -1 допустим только при vertices = [].
    const badStart = startSnapshot({ start: -1 });
    expect(isGraphFrame(graphFrame(badStart))).toBe(false);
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

  it("остриё directed-ребра не прячется под ячейкой цели (regression)", () => {
    // Линия directed-ребра больше не идёт center-to-center: она обрезается у
    // границы ячейки цели, чтобы стрелка (marker-end) не тонула под
    // непрозрачной ячейкой вершины. Проверяем фактическую геометрию против
    // центра ячейки цели, как его отрисовал рендерер (проценты ячейки — те
    // же единицы viewBox): остриё маркера — на границе ячейки или снаружи
    // неё, тело стрелки — снаружи.
    const snap = startSnapshot({ directed: true });
    const { containerEl } = renderToDOM(graphFrame(snap));
    const marker = containerEl.querySelector("marker#graph-arrow");
    expect(marker).not.toBeNull();
    // Остриё (x=10 в marker viewBox 0..10) выдаётся за конец линии на
    // (10 - refX) * markerWidth / 10 единиц viewBox по направлению линии.
    const refX = Number(marker?.getAttribute("refX"));
    const markerWidth = Number(marker?.getAttribute("markerWidth"));
    const tipPastEnd = (10 - refX) * (markerWidth / 10);
    for (const e of snap.edges) {
      const line = containerEl.querySelector(`line.graph-edge[data-edge='${e.from}-${e.to}']`);
      expect(line).not.toBeNull();
      const x1 = Number(line?.getAttribute("x1"));
      const y1 = Number(line?.getAttribute("y1"));
      const x2 = Number(line?.getAttribute("x2"));
      const y2 = Number(line?.getAttribute("y2"));
      // Центр ячейки цели — из позиционирования самой ячейки (viewBox 0..100
      // растянут на квадратный холст, поэтому проценты ячейки совпадают
      // с единицами viewBox; ячейка центрирована translate(-50%, -50%)).
      const cell = vertexCell(containerEl, e.to) as HTMLDivElement;
      const cx = parseFloat(cell.style.left);
      const cy = parseFloat(cell.style.top);
      const full = Math.hypot(cx - x1, cy - y1);
      // Направление линии source→target — остриё выдаётся вдоль него.
      const tipX = x2 + ((cx - x1) / full) * tipPastEnd;
      const tipY = y2 + ((cy - y1) / full) * tipPastEnd;
      const tipDist = Math.hypot(tipX - cx, tipY - cy);
      expect(tipDist).toBeGreaterThanOrEqual(GRAPH_NODE_RADIUS - 1e-9);
      // Хвост стрелки (x=0 маркера) — позади конца линии, дальше от центра
      // цели: вся стрелка лежит снаружи ячейки, на линии.
      const tailDist = Math.hypot(x2 - cx, y2 - cy) + refX * (markerWidth / 10);
      expect(tailDist).toBeGreaterThanOrEqual(GRAPH_NODE_RADIUS - 1e-9);
      // Обрезка не съела ребро: линия осталась длиной не меньше радиуса.
      expect(Math.hypot(x2 - x1, y2 - y1)).toBeGreaterThanOrEqual(GRAPH_NODE_RADIUS);
    }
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
      expect(left).toBeGreaterThanOrEqual(GRAPH_NODE_RADIUS);
      expect(left).toBeLessThanOrEqual(100 - GRAPH_NODE_RADIUS);
      expect(top).toBeGreaterThanOrEqual(GRAPH_NODE_RADIUS);
      expect(top).toBeLessThanOrEqual(100 - GRAPH_NODE_RADIUS);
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
      expect(farthest).toBeGreaterThan(GRAPH_NODE_RADIUS);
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
});
