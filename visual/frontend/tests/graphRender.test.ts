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
    expect(top.style.top).toBe("0%");
    expect(top.style.left).toBe("50%");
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
});

describe("renderFrame: геометрия холста", () => {
  it("координаты рёбер совпадают с позициями ячеек вершин (общий transform)", () => {
    const snap = startSnapshot();
    const { containerEl } = renderToDOM(graphFrame(snap));
    // Общий transform единичной окружности → 0..100: и атрибуты line,
    // и проценты ячеек считаются одной формулой ((x+1)*50, (y+1)*50).
    for (const e of snap.edges) {
      const line = containerEl.querySelector(`line.graph-edge[data-edge='${e.from}-${e.to}']`);
      const from = snap.vertices[e.from];
      const to = snap.vertices[e.to];
      expect(line?.getAttribute("x1")).toBe(String((from.x + 1) * 50));
      expect(line?.getAttribute("y1")).toBe(String((from.y + 1) * 50));
      expect(line?.getAttribute("x2")).toBe(String((to.x + 1) * 50));
      expect(line?.getAttribute("y2")).toBe(String((to.y + 1) * 50));
    }
    for (const v of snap.vertices) {
      const cell = vertexCell(containerEl, v.id) as HTMLDivElement;
      expect(cell.style.left).toBe(`${(v.x + 1) * 50}%`);
      expect(cell.style.top).toBe(`${(v.y + 1) * 50}%`);
    }
    // Толщина обводки — экранная: viewBox растягивается на холст,
    // non-scaling-stroke держит ширину в экранных пикселях.
    expect(containerEl.querySelector("line.graph-edge")?.getAttribute("vector-effect")).toBe(
      "non-scaling-stroke",
    );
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
