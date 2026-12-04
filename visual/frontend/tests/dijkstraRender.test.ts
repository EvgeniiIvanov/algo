// Тест шва фронта (docs/SPEC.md): рендер кадров kind="dijkstra" — снимки
// зеркалят серверные кадры (visual/render/dijkstra.go): взвешенная
// топология и список смежности, активная вершина/ребро и исход релаксации,
// актуальная/устаревшая запись кучи, очередь пар (distance, vertex),
// расстояния/предки, порядок обработки и путь/«пути нет».
// DOM ниже публичного renderer-интерфейса не проверяем.
import { describe, expect, it } from "vitest";
import { isDijkstraFrame, renderFrame } from "../src/render";
import type { DijkstraSnapshot, Frame } from "../src/types";
import { makeFrame, renderToDOM } from "./renderTestHelpers";

/** Позиции на единичной окружности — детерминированная круговая раскладка. */
function circlePositions(n: number): DijkstraSnapshot["vertices"] {
  return Array.from({ length: n }, (_, i) => {
    const angle = -Math.PI / 2 + (2 * Math.PI * i) / n;
    return { id: i, x: Math.cos(angle), y: Math.sin(angle) };
  });
}

/** Кадр kind="dijkstra" с типизированным снимком. */
function dijkstraFrame(data: DijkstraSnapshot, explanation = "пояснение шага"): Frame {
  return makeFrame("dijkstra", data, explanation);
}

/**
 * Известный граф: 0→1 (10), 0→2 (1), 2→1 (1), 1→3 (2), 2→3 (4).
 * Недорогой путь до 3 — 0 → 2 → 1 → 3 стоимостью 4.
 */
function baseSnapshot(overrides: Partial<DijkstraSnapshot> = {}): DijkstraSnapshot {
  return {
    directed: true,
    start: 0,
    target: 3,
    vertices: circlePositions(4),
    edges: [
      { from: 0, to: 1, weight: 10 },
      { from: 0, to: 2, weight: 1 },
      { from: 2, to: 1, weight: 1 },
      { from: 1, to: 3, weight: 2 },
      { from: 2, to: 3, weight: 4 },
    ],
    adjacencyList: [
      [
        { vertex: 1, weight: 10 },
        { vertex: 2, weight: 1 },
      ],
      [{ vertex: 3, weight: 2 }],
      [
        { vertex: 1, weight: 1 },
        { vertex: 3, weight: 4 },
      ],
      [],
    ],
    dist: [0, -1, -1, -1],
    prev: [-1, -1, -1, -1],
    processed: [],
    active: -1,
    edgeCheck: null,
    entry: null,
    heap: [{ distance: 0, vertex: 0 }],
    path: [],
    operation: "",
    result: "",
    ...overrides,
  };
}

function vertexCell(containerEl: HTMLElement, id: number): HTMLDivElement | null {
  return containerEl.querySelector<HTMLDivElement>(`.dijkstra-node[data-id="${id}"]`);
}

describe("isDijkstraFrame: снимки Дейкстры", () => {
  it("принимает стартовый и шаговые кадры", () => {
    expect(isDijkstraFrame(dijkstraFrame(baseSnapshot()))).toBe(true);
    expect(
      isDijkstraFrame(
        dijkstraFrame({
          ...baseSnapshot(),
          dist: [0, 2, 1, 4],
          prev: [-1, 2, 0, 1],
          processed: [0, 2, 1],
          active: 1,
          edgeCheck: { from: 1, to: 3, weight: 2, candidate: 4, relaxed: true },
          entry: { distance: 2, vertex: 1, stale: false },
          heap: [
            { distance: 4, vertex: 3 },
            { distance: 10, vertex: 1 },
          ],
          operation: "ребро 1→3",
        }),
      ),
    ).toBe(true);
    // Финальный кадр без цели: result подводит итог, path пуст.
    expect(
      isDijkstraFrame(
        dijkstraFrame(
          baseSnapshot({
            target: -1,
            dist: [0, 2, 1, 4],
            processed: [0, 2, 1, 3],
            result: "обход завершён: обработано 4 вершин",
          }),
        ),
      ),
    ).toBe(true);
  });

  it("отвергает неверные индексы, веса и формы записи кучи", () => {
    expect(isDijkstraFrame(dijkstraFrame(baseSnapshot({ start: 9 })))).toBe(false);
    expect(isDijkstraFrame(dijkstraFrame(baseSnapshot({ target: 9 })))).toBe(false);
    expect(isDijkstraFrame(dijkstraFrame(baseSnapshot({ active: 9 })))).toBe(false);
    expect(isDijkstraFrame(dijkstraFrame(baseSnapshot({ dist: [0, 2] })))).toBe(false);
    expect(isDijkstraFrame(dijkstraFrame(baseSnapshot({ prev: [-1, 9, -1, -1] })))).toBe(false);
    expect(isDijkstraFrame(dijkstraFrame(baseSnapshot({ processed: [0, 0] })))).toBe(false);
    expect(isDijkstraFrame(dijkstraFrame(baseSnapshot({ path: [0, 9] })))).toBe(false);
    expect(
      isDijkstraFrame(
        dijkstraFrame({
          ...baseSnapshot(),
          edges: [{ from: 0, to: 1, weight: -1 }],
        }),
      ),
    ).toBe(false);
    expect(
      isDijkstraFrame(
        dijkstraFrame({
          ...baseSnapshot(),
          adjacencyList: [[{ vertex: 2, weight: 1 }, { vertex: 1, weight: 1 }], [], [], []],
        }),
      ),
    ).toBe(false);
    // entry обязателен полем (null — шаг без записи), частичный объект кривой.
    const missingEntry = { ...baseSnapshot(), entry: undefined } as unknown as DijkstraSnapshot;
    expect(isDijkstraFrame(dijkstraFrame(missingEntry))).toBe(false);
    expect(
      isDijkstraFrame(
        dijkstraFrame({ ...baseSnapshot(), entry: { distance: -1, vertex: 0, stale: false } }),
      ),
    ).toBe(false);
    expect(
      isDijkstraFrame(
        dijkstraFrame({ ...baseSnapshot(), entry: { distance: 0, vertex: 9, stale: false } }),
      ),
    ).toBe(false);
    expect(
      isDijkstraFrame(
        dijkstraFrame({ ...baseSnapshot(), heap: [{ distance: -1, vertex: 0 }] }),
      ),
    ).toBe(false);
    expect(
      isDijkstraFrame(
        dijkstraFrame({
          ...baseSnapshot(),
          edgeCheck: { from: 0, to: 1, weight: 10, candidate: 10, relaxed: "yes" },
        } as unknown as DijkstraSnapshot),
      ),
    ).toBe(false);
  });
});

describe("renderFrame: граф и веса", () => {
  it("рисует вершины и взвешенные рёбра, подписи весов", () => {
    const { ok, explanationEl, containerEl } = renderToDOM(
      dijkstraFrame(baseSnapshot(), "Дейкстра на ориентированном взвешенном графе"),
    );
    expect(ok).toBe(true);
    expect(explanationEl.textContent).toContain("Дейкстра");
    for (let id = 0; id < 4; id++) {
      expect(vertexCell(containerEl, id)).not.toBeNull();
    }
    expect(containerEl.querySelectorAll("line.graph-edge")).toHaveLength(5);
    const weight = containerEl.querySelector("text.dijkstra-weight[data-edge='0-1']");
    expect(weight?.textContent).toBe("10");
    expect(containerEl.querySelector(".dijkstra-mode")?.textContent).toContain("старт: 0");
    expect(containerEl.querySelector(".dijkstra-mode")?.textContent).toContain("цель: 3");
    expect(containerEl.querySelector(".dijkstra-mode")?.textContent).toContain("ориентированный");
  });

  it("directed-граф рисует стрелки, undirected — нет", () => {
    const directed = renderToDOM(dijkstraFrame(baseSnapshot()));
    expect(directed.containerEl.querySelector("marker#dijkstra-arrow")).not.toBeNull();
    expect(
      directed.containerEl.querySelector("line.graph-edge")?.getAttribute("marker-end"),
    ).toBe("url(#dijkstra-arrow)");

    const undirected = renderToDOM(dijkstraFrame(baseSnapshot({ directed: false })));
    expect(undirected.containerEl.querySelector("marker#dijkstra-arrow")).toBeNull();
    expect(
      undirected.containerEl.querySelector("line.graph-edge")?.getAttribute("marker-end"),
    ).toBeNull();
  });

  it("рисует расстояния, предков и порядок обработки", () => {
    const { containerEl } = renderToDOM(
      dijkstraFrame(
        baseSnapshot({
          dist: [0, 2, 1, 4],
          prev: [-1, 2, 0, 1],
          processed: [0, 2, 1],
        }),
      ),
    );
    expect(vertexCell(containerEl, 1)?.dataset.dist).toBe("2");
    expect(vertexCell(containerEl, 1)?.dataset.prev).toBe("2");
    const items = containerEl.querySelectorAll(".dijkstra-dist-item");
    expect(items).toHaveLength(4);
    expect(items[3].textContent).toBe("3: 4 (предок 1)");
    expect(containerEl.querySelector(".dijkstra-processed")?.textContent).toBe(
      "Порядок обработки: 0 → 2 → 1",
    );
    expect(vertexCell(containerEl, 0)?.classList.contains("visited")).toBe(true);
    expect(vertexCell(containerEl, 3)?.classList.contains("visited")).toBe(false);
  });
});

describe("renderFrame: релаксация и устаревшая запись", () => {
  it("успешная релаксация подсвечивает ребро и обновляет расстояния", () => {
    const { containerEl } = renderToDOM(
      dijkstraFrame(
        baseSnapshot({
          dist: [0, 2, 1, 4],
          prev: [-1, 2, 0, 1],
          processed: [0, 2, 1],
          active: 1,
          edgeCheck: { from: 1, to: 3, weight: 2, candidate: 4, relaxed: true },
          operation: "ребро 1→3",
        }),
      ),
    );
    const edge = containerEl.querySelector("line.graph-edge[data-edge='1-3']");
    expect(edge?.classList.contains("active")).toBe(true);
    expect(edge?.getAttribute("data-state")).toBe("relaxed");
    const check = containerEl.querySelector(".dijkstra-edge-check");
    expect(check?.getAttribute("data-relaxed")).toBe("true");
    expect(check?.textContent).toContain("кандидат 4 — улучшение");
    expect(vertexCell(containerEl, 1)?.classList.contains("active")).toBe(true);
  });

  it("неуспешная релаксация не меняет состояние", () => {
    const { containerEl } = renderToDOM(
      dijkstraFrame(
        baseSnapshot({
          dist: [0, 5, 1, -1],
          prev: [-1, 0, 0, -1],
          processed: [0],
          active: 0,
          edgeCheck: { from: 0, to: 1, weight: 10, candidate: 10, relaxed: false },
          operation: "ребро 0→1",
        }),
      ),
    );
    const edge = containerEl.querySelector("line.graph-edge[data-edge='0-1']");
    expect(edge?.getAttribute("data-state")).toBe("unchanged");
    const check = containerEl.querySelector(".dijkstra-edge-check");
    expect(check?.getAttribute("data-relaxed")).toBe("false");
    expect(check?.textContent).toContain("без изменений");
  });

  it("устаревшая запись кучи подписана явно", () => {
    const { containerEl } = renderToDOM(
      dijkstraFrame(
        baseSnapshot({
          dist: [0, 2, 1, 4],
          prev: [-1, 2, 0, 1],
          processed: [0, 2, 1],
          active: 1,
          entry: { distance: 10, vertex: 1, stale: true },
          heap: [{ distance: 4, vertex: 3 }],
          operation: "устаревшая запись (10, 1)",
        }),
      ),
    );
    const entry = containerEl.querySelector(".dijkstra-entry");
    expect(entry?.getAttribute("data-stale")).toBe("true");
    expect(entry?.textContent).toBe("Устаревшая запись кучи: (10, 1) — пропущена");
    const heapItems = containerEl.querySelectorAll(".dijkstra-heap-item");
    expect(heapItems).toHaveLength(1);
    expect(heapItems[0].textContent).toBe("(4, 3)");
  });

  it("актуальная запись кучи не помечается устаревшей", () => {
    const { containerEl } = renderToDOM(
      dijkstraFrame(
        baseSnapshot({
          active: 0,
          entry: { distance: 0, vertex: 0, stale: false },
          heap: [{ distance: 0, vertex: 0 }],
        }),
      ),
    );
    const entry = containerEl.querySelector(".dijkstra-entry");
    expect(entry?.getAttribute("data-stale")).toBe("false");
    expect(entry?.textContent).toBe("Запись кучи: (0, 0)");
  });

  it("пустая очередь подписана явно", () => {
    const { containerEl } = renderToDOM(dijkstraFrame(baseSnapshot({ heap: [] })));
    expect(containerEl.querySelector(".dijkstra-heap-empty")?.textContent).toBe("Куча пуста");
  });
});

describe("renderFrame: путь и итог", () => {
  it("успешный путь: строка пути и подсветка on-path", () => {
    const { containerEl } = renderToDOM(
      dijkstraFrame(
        baseSnapshot({
          dist: [0, 2, 1, 4],
          prev: [-1, 2, 0, 1],
          processed: [0, 2, 1, 3],
          path: [0, 2, 1, 3],
          operation: "итог",
          result: "кратчайший путь до 3: 0 → 2 → 1 → 3 (стоимость 4)",
        }),
      ),
    );
    expect(containerEl.querySelector(".dijkstra-path")?.textContent).toBe(
      "Кратчайший путь: 0 → 2 → 1 → 3",
    );
    for (const id of [0, 2, 1, 3]) {
      expect(vertexCell(containerEl, id)?.classList.contains("on-path")).toBe(true);
    }
    expect(containerEl.querySelector(".dijkstra-result")?.getAttribute("data-result")).toBe(
      "кратчайший путь до 3: 0 → 2 → 1 → 3 (стоимость 4)",
    );
  });

  it("старт равен цели: путь из одной вершины и подсветка on-path", () => {
    const { containerEl } = renderToDOM(
      dijkstraFrame(
        baseSnapshot({
          target: 0,
          dist: [0, 2, 1, 4],
          prev: [-1, 2, 0, 1],
          processed: [0, 2, 1, 3],
          path: [0],
          operation: "итог",
          result: "кратчайший путь до 0: 0 (стоимость 0)",
        }),
      ),
    );
    expect(containerEl.querySelector(".dijkstra-path")?.textContent).toBe("Кратчайший путь: 0");
    expect(vertexCell(containerEl, 0)?.classList.contains("on-path")).toBe(true);
    expect(containerEl.querySelectorAll(".dijkstra-node.on-path")).toHaveLength(1);
    expect(containerEl.querySelector(".dijkstra-result")?.textContent).toBe(
      "Результат: кратчайший путь до 0: 0 (стоимость 0)",
    );
  });

  it("недостижимая цель: итог «пути нет» без строки пути", () => {
    const { containerEl } = renderToDOM(
      dijkstraFrame(
        baseSnapshot({
          dist: [0, -1, -1, -1],
          processed: [0],
          operation: "итог",
          result: "пути нет: вершина 3 недостижима из 0",
        }),
      ),
    );
    expect(containerEl.querySelector(".dijkstra-result")?.textContent).toBe(
      "Результат: пути нет: вершина 3 недостижима из 0",
    );
    expect(containerEl.querySelector(".dijkstra-path")).toBeNull();
  });

  it("перерисовывает снимок целиком: подсветки не переживают кадр", () => {
    const first = renderToDOM(
      dijkstraFrame(
        baseSnapshot({
          active: 1,
          processed: [0, 2, 1],
          path: [0, 1],
        }),
      ),
    );
    expect(first.containerEl.querySelectorAll(".dijkstra-node.active")).toHaveLength(1);
    const replaced = renderFrame(
      dijkstraFrame(baseSnapshot(), "исходное состояние заново"),
      first.explanationEl,
      first.containerEl,
    );
    expect(replaced).toBe(true);
    expect(first.containerEl.querySelectorAll(".dijkstra-node.active")).toHaveLength(0);
    expect(first.containerEl.querySelectorAll(".dijkstra-node.on-path")).toHaveLength(0);
    expect(vertexCell(first.containerEl, 0)).not.toBeNull();
  });
});
