// Тест шва фронта (docs/SPEC.md): разбор ввода Дейкстры, построение URL
// маршрута /api/run/dijkstra и зеркальная валидация полей и лимитов
// (зеркало visual/server/dijkstra.go). Сервер перепроверяет — он авторитетен.
import { describe, expect, it } from "vitest";
import {
  DIJKSTRA_WEIGHT_MAX,
  DIJKSTRA_WEIGHT_MIN,
  MAX_DIJKSTRA_EDGES,
  MAX_DIJKSTRA_VERTICES,
  MIN_DIJKSTRA_VERTICES,
  parseDijkstraDirected,
  parseDijkstraEdgesInput,
  parseDijkstraScenario,
  parseDijkstraVertices,
  type DijkstraFormFields,
} from "../src/dijkstra";
import { buildDijkstraRunURL } from "../src/sse";

/** Валидные поля формы по умолчанию; переопределения — вторым аргументом. */
function fields(overrides: Partial<DijkstraFormFields> = {}): DijkstraFormFields {
  return {
    vertices: "5",
    edges: "0 1 10\n0 2 1\n2 1 1\n1 3 2\n2 3 4",
    directed: "false",
    start: "0",
    target: "3",
    ...overrides,
  };
}

describe("parseDijkstraVertices", () => {
  it("принимает целые 1..20", () => {
    expect(parseDijkstraVertices("1")).toBe(1);
    expect(parseDijkstraVertices("5")).toBe(5);
    expect(parseDijkstraVertices(" 20 ")).toBe(20);
    expect(MIN_DIJKSTRA_VERTICES).toBe(1);
    expect(MAX_DIJKSTRA_VERTICES).toBe(20);
  });

  it("отвергает нецелое, мусор и вне 1..20", () => {
    expect(() => parseDijkstraVertices("")).toThrow("не удалось разобрать");
    expect(() => parseDijkstraVertices("пять")).toThrow("не удалось разобрать");
    expect(() => parseDijkstraVertices("2.5")).toThrow("не удалось разобрать");
    expect(() => parseDijkstraVertices("0")).toThrow("от 1 до 20");
    expect(() => parseDijkstraVertices("21")).toThrow("от 1 до 20");
    expect(() => parseDijkstraVertices("-1")).toThrow("от 1 до 20");
  });
});

describe("parseDijkstraEdgesInput", () => {
  it("разбирает тройки «u v weight», пустые строки игнорирует", () => {
    expect(parseDijkstraEdgesInput("0 1 5\n0 2 0", 4, false)).toEqual([
      { u: 0, v: 1, weight: 5 },
      { u: 0, v: 2, weight: 0 },
    ]);
    expect(parseDijkstraEdgesInput("\n  1 2 7  \n\n", 4, false)).toEqual([
      { u: 1, v: 2, weight: 7 },
    ]);
    expect(parseDijkstraEdgesInput("", 4, false)).toEqual([]);
    expect(parseDijkstraEdgesInput("\n\n", 4, false)).toEqual([]);
  });

  it("отвергает не три числа, нецелое и вне диапазона", () => {
    expect(() => parseDijkstraEdgesInput("0 1", 4, false)).toThrow("ровно три числа");
    expect(() => parseDijkstraEdgesInput("0 1 2 3", 4, false)).toThrow("ровно три числа");
    expect(() => parseDijkstraEdgesInput("0 x 1", 4, false)).toThrow("не удалось разобрать");
    expect(() => parseDijkstraEdgesInput("0 1 x", 4, false)).toThrow("не удалось разобрать");
    expect(() => parseDijkstraEdgesInput("0 4 1", 4, false)).toThrow(
      "вне диапазона вершин 0..3",
    );
    expect(() => parseDijkstraEdgesInput("4 0 1", 4, false)).toThrow(
      "вне диапазона вершин 0..3",
    );
    expect(() => parseDijkstraEdgesInput("-1 2 1", 4, false)).toThrow(
      "вне диапазона вершин 0..3",
    );
  });

  it("отвергает отрицательный и слишком большой вес", () => {
    expect(() => parseDijkstraEdgesInput("0 1 -1", 4, false)).toThrow("вес -1 вне диапазона 0..1000");
    expect(() => parseDijkstraEdgesInput("0 1 1001", 4, false)).toThrow(
      "вес 1001 вне диапазона 0..1000",
    );
    expect(DIJKSTRA_WEIGHT_MIN).toBe(0);
    expect(DIJKSTRA_WEIGHT_MAX).toBe(1000);
  });

  it("отвергает дубликат в undirected в обоих порядках и принимает в directed", () => {
    expect(() => parseDijkstraEdgesInput("0 1 5\n1 0 7", 4, false)).toThrow("дубликат ребра");
    expect(() => parseDijkstraEdgesInput("0 1 5\n0 1 9", 4, false)).toThrow("дубликат ребра");
    expect(parseDijkstraEdgesInput("0 1 5\n1 0 7", 4, true)).toEqual([
      { u: 0, v: 1, weight: 5 },
      { u: 1, v: 0, weight: 7 },
    ]);
  });

  it("применяет лимит 100 рёбер", () => {
    expect(MAX_DIJKSTRA_EDGES).toBe(100);
    const pairs: string[] = [];
    for (let u = 0; u < 20 && pairs.length < 100; u++) {
      for (let v = u + 1; v < 20 && pairs.length < 100; v++) {
        pairs.push(`${u} ${v} 1`);
      }
    }
    expect(parseDijkstraEdgesInput(pairs.join("\n"), 20, false)).toHaveLength(100);
    expect(() =>
      parseDijkstraEdgesInput(pairs.join("\n") + "\n1 2 1", 20, false),
    ).toThrow("не более 100 рёбер");
  });
});

describe("parseDijkstraDirected", () => {
  it("directed — ровно true или false", () => {
    expect(parseDijkstraDirected("true")).toBe(true);
    expect(parseDijkstraDirected("false")).toBe(false);
    expect(() => parseDijkstraDirected("1")).toThrow("ровно true или false");
    expect(() => parseDijkstraDirected("True")).toThrow("ровно true или false");
  });
});

describe("parseDijkstraScenario", () => {
  it("разбирает валидный вход целиком и без цели", () => {
    expect(parseDijkstraScenario(fields())).toEqual({
      vertices: 5,
      edges: [
        { u: 0, v: 1, weight: 10 },
        { u: 0, v: 2, weight: 1 },
        { u: 2, v: 1, weight: 1 },
        { u: 1, v: 3, weight: 2 },
        { u: 2, v: 3, weight: 4 },
      ],
      directed: false,
      start: 0,
      target: 3,
    });
    expect(parseDijkstraScenario(fields({ target: "" })).target).toBeNull();
    expect(parseDijkstraScenario(fields({ target: "  " })).target).toBeNull();
  });

  it("start обязателен, диапазон проверяется", () => {
    expect(() => parseDijkstraScenario(fields({ start: "" }))).toThrow("start обязателен");
    expect(() => parseDijkstraScenario(fields({ start: "   " }))).toThrow("start обязателен");
    expect(() => parseDijkstraScenario(fields({ start: "5" }))).toThrow(
      "start 5 вне диапазона вершин 0..4",
    );
    expect(() => parseDijkstraScenario(fields({ start: "ноль" }))).toThrow(
      "не удалось разобрать",
    );
  });

  it("target необязателен, но обязан существовать", () => {
    expect(parseDijkstraScenario(fields({ target: "4" })).target).toBe(4);
    expect(() => parseDijkstraScenario(fields({ target: "5" }))).toThrow(
      "target 5 вне диапазона вершин 0..4",
    );
    expect(() => parseDijkstraScenario(fields({ target: "-1" }))).toThrow(
      "вне диапазона вершин",
    );
    expect(() => parseDijkstraScenario(fields({ target: "три" }))).toThrow(
      "не удалось разобрать",
    );
  });

  it("зеркалит лимиты сервера: 1..20 вершин, веса 0..1000, 100 рёбер", () => {
    expect(() => parseDijkstraScenario(fields({ vertices: "0" }))).toThrow("от 1 до 20");
    expect(() => parseDijkstraScenario(fields({ vertices: "21" }))).toThrow("от 1 до 20");
    expect(() => parseDijkstraScenario(fields({ edges: "0 1 -1" }))).toThrow(
      "вес -1 вне диапазона",
    );
    const tooMany: string[] = [];
    for (let u = 0; u < 20; u++) {
      for (let v = u + 1; v < 20; v++) {
        if (tooMany.length > 100) break;
        tooMany.push(`${u} ${v} 1`);
      }
    }
    expect(() => parseDijkstraScenario(fields({ vertices: "20", edges: tooMany.join("\n") }))).toThrow(
      "не более 100 рёбер",
    );
  });
});

describe("buildDijkstraRunURL", () => {
  it("строит URL маршрута /api/run/dijkstra с закодированными рёбрами", () => {
    const url = buildDijkstraRunURL(
      parseDijkstraScenario(
        fields({ vertices: "5", edges: "0 1 10\n0 2 1", directed: "false", start: "0", target: "3" }),
      ),
    );
    expect(url).toBe(
      "/api/run/dijkstra?vertices=5&edges=0+1+10%0A0+2+1&directed=false&start=0&target=3",
    );
  });

  it("без цели URL не содержит параметра target", () => {
    const url = buildDijkstraRunURL(parseDijkstraScenario(fields({ target: "" })));
    expect(url).not.toContain("target=");
  });

  it("пустой список рёбер уезжает пустым параметром edges", () => {
    const url = buildDijkstraRunURL(
      parseDijkstraScenario(fields({ vertices: "3", edges: "", start: "1", target: "" })),
    );
    expect(url).toBe("/api/run/dijkstra?vertices=3&edges=&directed=false&start=1");
  });

  it("directed сериализуется в параметре directed", () => {
    const url = buildDijkstraRunURL(
      parseDijkstraScenario(fields({ directed: "true", target: "" })),
    );
    expect(url).toContain("directed=true");
  });
});
