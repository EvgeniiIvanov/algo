// Тест шва фронта (docs/SPEC.md): разбор ввода графа, построение URL
// маршрута /api/run/graph и зеркальная валидация полей и лимитов
// (зеркало visual/server/graph.go). Сервер перепроверяет — он авторитетен.
import { describe, expect, it } from "vitest";
import {
  MAX_GRAPH_EDGES,
  MAX_GRAPH_VERTICES,
  parseGraphDirected,
  parseGraphEdgesInput,
  parseGraphMode,
  parseGraphScenario,
  parseGraphVertices,
  type GraphFormFields,
} from "../src/graph";
import { buildGraphRunURL } from "../src/sse";

/** Валидные поля формы по умолчанию; переопределения — вторым аргументом. */
function fields(overrides: Partial<GraphFormFields> = {}): GraphFormFields {
  return {
    vertices: "4",
    edges: "0 1\n0 2\n1 3\n2 3",
    directed: "false",
    mode: "dfs",
    start: "0",
    ...overrides,
  };
}

describe("parseGraphVertices", () => {
  it("принимает целые 0..20", () => {
    expect(parseGraphVertices("0")).toBe(0);
    expect(parseGraphVertices("5")).toBe(5);
    expect(parseGraphVertices(" 20 ")).toBe(20);
  });

  it("отвергает нецелое, мусор и вне 0..20", () => {
    expect(() => parseGraphVertices("")).toThrow("не удалось разобрать");
    expect(() => parseGraphVertices("шесть")).toThrow("не удалось разобрать");
    expect(() => parseGraphVertices("2.5")).toThrow("не удалось разобрать");
    expect(() => parseGraphVertices("21")).toThrow("от 0 до 20");
    expect(() => parseGraphVertices("-1")).toThrow("от 0 до 20");
    expect(MAX_GRAPH_VERTICES).toBe(20);
  });
});

describe("parseGraphEdgesInput", () => {
  it("разбирает пары «u v» по одной на строке, пустые строки игнорирует", () => {
    expect(parseGraphEdgesInput("0 1\n0 2", 4, false)).toEqual([
      { u: 0, v: 1 },
      { u: 0, v: 2 },
    ]);
    expect(parseGraphEdgesInput("\n  1 2  \n\n", 4, false)).toEqual([{ u: 1, v: 2 }]);
    expect(parseGraphEdgesInput("", 4, false)).toEqual([]);
    expect(parseGraphEdgesInput("\n\n", 4, false)).toEqual([]);
  });

  it("отвергает не два числа, нецелое и вне диапазона", () => {
    expect(() => parseGraphEdgesInput("0", 4, false)).toThrow("ровно два числа");
    expect(() => parseGraphEdgesInput("0 1 2", 4, false)).toThrow("ровно два числа");
    expect(() => parseGraphEdgesInput("0 x", 4, false)).toThrow("не удалось разобрать");
    expect(() => parseGraphEdgesInput("0 4", 4, false)).toThrow("вне диапазона вершин 0..3");
    expect(() => parseGraphEdgesInput("4 0", 4, false)).toThrow("вне диапазона вершин 0..3");
    expect(() => parseGraphEdgesInput("-1 2", 4, false)).toThrow("вне диапазона вершин 0..3");
  });

  // Регрессия тикета 69: при vertices=0 ребро «0 1» отклоняется отдельной
  // ошибкой о пустом графе, а не диапазоном 0..-1 (который раньше не
  // пропускал пользователя до серверного сообщения).
  it("на пустом графе ребро отклоняется сообщением о пустом графе, без 0..-1", () => {
    let message = "";
    try {
      parseGraphEdgesInput("0 1", 0, false);
    } catch (err) {
      message = (err as Error).message;
    }
    expect(message).toContain("строка 1: граф без вершин");
    expect(message).toContain("0 1");
    expect(message).not.toContain("0..-1");
  });

  it("отвергает дубликат в undirected в обоих порядках и принимает в directed", () => {
    expect(() => parseGraphEdgesInput("0 1\n1 0", 4, false)).toThrow("дубликат ребра");
    expect(() => parseGraphEdgesInput("0 1\n0 1", 4, false)).toThrow("дубликат ребра");
    expect(parseGraphEdgesInput("0 1\n1 0", 4, true)).toEqual([
      { u: 0, v: 1 },
      { u: 1, v: 0 },
    ]);
  });

  it("применяет лимит 100 рёбер", () => {
    expect(MAX_GRAPH_EDGES).toBe(100);
    // 100 заведомо уникальных undirected-пар (u < v) на 20 вершинах.
    const chain: string[] = [];
    for (let u = 0; u < 20 && chain.length < 100; u++) {
      for (let v = u + 1; v < 20 && chain.length < 100; v++) {
        chain.push(`${u} ${v}`);
      }
    }
    expect(parseGraphEdgesInput(chain.join("\n"), 20, false)).toHaveLength(100);
    // 101-е ребро отклоняется.
    expect(() => parseGraphEdgesInput(chain.join("\n") + "\n1 2", 20, false)).toThrow(
      "не более 100 рёбер",
    );
  });
});

describe("parseGraphMode и parseGraphDirected", () => {
  it("режим — ровно dfs, bfs или cycles, без обрезки пробелов (зеркало сервера)", () => {
    expect(parseGraphMode("dfs")).toBe("dfs");
    expect(parseGraphMode("bfs")).toBe("bfs");
    expect(parseGraphMode("cycles")).toBe("cycles");
    expect(() => parseGraphMode("")).toThrow("неизвестный режим «»");
    expect(() => parseGraphMode(" dfs ")).toThrow("неизвестный режим « dfs »");
    expect(() => parseGraphMode("walk")).toThrow("неизвестный режим «walk»");
  });

  it("directed — ровно true или false", () => {
    expect(parseGraphDirected("true")).toBe(true);
    expect(parseGraphDirected("false")).toBe(false);
    expect(() => parseGraphDirected("1")).toThrow("ровно true или false");
    expect(() => parseGraphDirected("True")).toThrow("ровно true или false");
  });
});

describe("parseGraphScenario", () => {
  it("разбирает валидный вход целиком", () => {
    expect(parseGraphScenario(fields())).toEqual({
      vertices: 4,
      edges: [
        { u: 0, v: 1 },
        { u: 0, v: 2 },
        { u: 1, v: 3 },
        { u: 2, v: 3 },
      ],
      directed: false,
      mode: "dfs",
      start: 0,
      target: null,
    });
  });

  it("start обязателен для dfs и bfs, диапазон проверяется", () => {
    expect(() => parseGraphScenario(fields({ start: "" }))).toThrow(
      "start обязателен для режима dfs",
    );
    expect(() => parseGraphScenario(fields({ mode: "bfs", start: "" }))).toThrow(
      "start обязателен для режима bfs",
    );
    expect(() => parseGraphScenario(fields({ start: "4" }))).toThrow("вне диапазона вершин 0..3");
    expect(() => parseGraphScenario(fields({ start: "ноль" }))).toThrow("не удалось разобрать");
  });

  it("target — только bfs", () => {
    expect(() => parseGraphScenario(fields({ target: "2" }))).toThrow(
      "target принимается только в режиме bfs (передан в режиме dfs)",
    );
    expect(() =>
      parseGraphScenario(fields({ mode: "cycles", target: "2", start: "" })),
    ).toThrow("target принимается только в режиме bfs");
  });

  it("bfs target: синтаксис и диапазон зеркалят сервер", () => {
    expect(parseGraphScenario(fields({ mode: "bfs", target: "3" })).target).toBe(3);
    expect(() => parseGraphScenario(fields({ mode: "bfs", target: "три" }))).toThrow(
      "не удалось разобрать",
    );
    expect(() => parseGraphScenario(fields({ mode: "bfs", target: "4" }))).toThrow(
      "target 4 вне диапазона вершин 0..3",
    );
    expect(() => parseGraphScenario(fields({ mode: "bfs", target: "-1" }))).toThrow(
      "вне диапазона вершин",
    );
  });

  it("cycles не принимает start", () => {
    expect(() => parseGraphScenario(fields({ mode: "cycles", start: "0" }))).toThrow(
      "start не принимается в режиме cycles",
    );
  });

  it("start и target из одних пробелов — параметр не задан (зеркало сервера)", () => {
    // Пустое поле и поле из пробелов — отсутствие параметра: «start обязателен»,
    // а не «не удалось разобрать».
    expect(() => parseGraphScenario(fields({ start: "   " }))).toThrow(
      "start обязателен для режима dfs",
    );
    // В cycles пробельный start тоже считается незаданным — сценарий валиден.
    const cyclesWithBlankStart = parseGraphScenario(fields({ mode: "cycles", start: "  " }));
    expect(cyclesWithBlankStart.start).toBeNull();
    expect(cyclesWithBlankStart.mode).toBe("cycles");
    // Пробельный target в dfs — незаданный target: сценарий валиден.
    expect(parseGraphScenario(fields({ target: "  " })).target).toBeNull();
  });

  it("dfs и bfs на пустом графе (0 вершин) отклоняются", () => {
    expect(() => parseGraphScenario(fields({ vertices: "0", edges: "", start: "0" }))).toThrow(
      "граф без вершин: обходу dfs не с чего начаться",
    );
    expect(() =>
      parseGraphScenario(fields({ mode: "bfs", vertices: "0", edges: "", start: "0" })),
    ).toThrow("граф без вершин: обходу bfs не с чего начаться");
  });

  // UI-путь регрессии тикета 69: форма с vertices=0 и ребром «0 1» должна
  // получать сообщение о пустом графе, а не бессмысленный диапазон 0..-1.
  it("ребро на пустом графе отклоняется сообщением о пустом графе до Run", () => {
    const act = () => parseGraphScenario(fields({ vertices: "0", edges: "0 1" }));
    expect(act).toThrow("граф без вершин");
    expect(act).not.toThrow("0..-1");
  });

  it("зеркалит лимиты сервера: 20 вершин и 100 рёбер", () => {
    expect(() => parseGraphScenario(fields({ vertices: "21" }))).toThrow("от 0 до 20");
    const tooMany: string[] = [];
    outer: for (let u = 0; u < 20; u++) {
      for (let v = u + 1; v < 20; v++) {
        if (tooMany.length > 100) break outer;
        tooMany.push(`${u} ${v}`);
      }
    }
    expect(() => parseGraphScenario(fields({ vertices: "20", edges: tooMany.join("\n") }))).toThrow(
      "не более 100 рёбер",
    );
  });
});

describe("buildGraphRunURL", () => {
  it("строит URL маршрута /api/run/graph с закодированными рёбрами", () => {
    const url = buildGraphRunURL(parseGraphScenario(fields()));
    expect(url).toBe(
      "/api/run/graph?vertices=4&edges=0+1%0A0+2%0A1+3%0A2+3&directed=false&mode=dfs&start=0",
    );
  });

  it("пустой список рёбер уезжает пустым параметром edges", () => {
    const url = buildGraphRunURL(parseGraphScenario(fields({ edges: "", vertices: "3", start: "1" })));
    expect(url).toBe("/api/run/graph?vertices=3&edges=&directed=false&mode=dfs&start=1");
  });

  it("directed и target сериализуются в значении режима и параметре target", () => {
    const url = buildGraphRunURL(
      parseGraphScenario(fields({ directed: "true", mode: "bfs", target: "3" })),
    );
    expect(url).toBe(
      "/api/run/graph?vertices=4&edges=0+1%0A0+2%0A1+3%0A2+3&directed=true&mode=bfs&start=0&target=3",
    );
  });

  it("bfs без target — URL без параметра target", () => {
    const url = buildGraphRunURL(parseGraphScenario(fields({ mode: "bfs" })));
    expect(url).toBe(
      "/api/run/graph?vertices=4&edges=0+1%0A0+2%0A1+3%0A2+3&directed=false&mode=bfs&start=0",
    );
  });

  it("cycles не получает параметр start", () => {
    const url = buildGraphRunURL(
      parseGraphScenario(fields({ mode: "cycles", start: "" })),
    );
    expect(url).toContain("mode=cycles");
    expect(url).not.toContain("start=");
  });

  it("cycles на пустом графе — валидный URL без start и target", () => {
    const scenario = parseGraphScenario(
      fields({ mode: "cycles", vertices: "0", edges: "", start: "" }),
    );
    expect(scenario.start).toBeNull();
    expect(scenario.vertices).toBe(0);
    expect(buildGraphRunURL(scenario)).toBe(
      "/api/run/graph?vertices=0&edges=&directed=false&mode=cycles",
    );
  });
});
