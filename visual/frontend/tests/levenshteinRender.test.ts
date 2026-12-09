// Тест шва фронта (docs/SPEC.md): рендер кадров kind="levenshtein" —
// снимки зеркалят серверные кадры (visual/render/levenshtein.go): source/
// target как rune, DP-таблица с неизвестными ячейками, активная ячейка,
// кандидаты и выбранная операция, фазы, путь обратного прохода и итоговый
// edit script. DOM ниже публичного renderer-интерфейса не проверяем.
import { describe, expect, it } from "vitest";
import { isLevenshteinFrame } from "../src/render";
import type { Frame, LevenshteinCell, LevenshteinSnapshot } from "../src/types";
import { makeFrame, renderToDOM } from "./renderTestHelpers";

/** Таблица снимка: значения и множество вычисленных координат. */
function makeTable(values: number[][], knownCells: string[] = []): LevenshteinCell[][] {
  const known = new Set(knownCells);
  return values.map((row, i) =>
    row.map((value, j) => ({ value, known: known.has(`${i},${j}`) })),
  );
}

/** Значения пустой таблицы 4×4 для source/target длиной 3. */
const EMPTY_VALUES = [
  [0, 0, 0, 0],
  [0, 0, 0, 0],
  [0, 0, 0, 0],
  [0, 0, 0, 0],
];

/** Снимок Левенштейна с разумными значениями по умолчанию. */
function snapshot(overrides: Partial<LevenshteinSnapshot> = {}): LevenshteinSnapshot {
  return {
    source: ["c", "a", "t"],
    target: ["c", "u", "t"],
    table: makeTable(EMPTY_VALUES),
    phase: "base",
    active: null,
    candidates: null,
    chosen: "",
    path: [],
    distance: -1,
    script: [],
    ...overrides,
  };
}

/** Кадр kind="levenshtein" с типизированным снимком. */
function levenshteinFrame(data: LevenshteinSnapshot, explanation = "пояснение шага"): Frame {
  return makeFrame("levenshtein", data, explanation);
}

describe("isLevenshteinFrame: снимки Левенштейна", () => {
  it("принимает исходный кадр с неизвестной таблицей", () => {
    expect(isLevenshteinFrame(levenshteinFrame(snapshot()))).toBe(true);
  });

  it("принимает fill-кадр с кандидатами и активной ячейкой", () => {
    const table = makeTable(
      [
        [0, 1, 2, 3],
        [1, 0, 0, 0],
        [0, 0, 0, 0],
        [0, 0, 0, 0],
      ],
      ["0,0", "0,1", "0,2", "0,3", "1,0", "1,1"],
    );
    expect(
      isLevenshteinFrame(
        levenshteinFrame(
          snapshot({
            table,
            phase: "fill",
            active: { i: 1, j: 1 },
            candidates: { delete: 2, insert: 2, diag: 0, diagOp: "match" },
            chosen: "match",
          }),
        ),
      ),
    ).toBe(true);
  });

  it("принимает backtrack-кадр с путём", () => {
    expect(
      isLevenshteinFrame(
        levenshteinFrame(
          snapshot({
            phase: "backtrack",
            active: { i: 3, j: 3 },
            chosen: "match",
            path: [
              { i: 3, j: 3, op: "match", a: "t", b: "t", nextI: 2, nextJ: 2 },
            ],
          }),
        ),
      ),
    ).toBe(true);
  });

  it("принимает итоговый кадр с расстоянием и script", () => {
    expect(
      isLevenshteinFrame(
        levenshteinFrame(
          snapshot({
            phase: "result",
            distance: 1,
            script: [
              { op: "match", a: "c", b: "c" },
              { op: "replace", a: "a", b: "u" },
              { op: "match", a: "t", b: "t" },
            ],
          }),
        ),
      ),
    ).toBe(true);
  });

  it("отвергает чужой kind и рассогласованную таблицу", () => {
    expect(isLevenshteinFrame(makeFrame("heap", snapshot()))).toBe(false);

    const shortRow = snapshot();
    shortRow.table = [[{ value: 0, known: false }]];
    expect(isLevenshteinFrame(levenshteinFrame(shortRow))).toBe(false);
  });

  it("отвергает неизвестную фазу, активную ячейку вне таблицы и операцию", () => {
    expect(
      isLevenshteinFrame(levenshteinFrame(snapshot({ phase: "unknown" as never }))),
    ).toBe(false);
    expect(
      isLevenshteinFrame(levenshteinFrame(snapshot({ active: { i: 9, j: 0 } }))),
    ).toBe(false);
    expect(isLevenshteinFrame(levenshteinFrame(snapshot({ chosen: "copy" })))).toBe(false);
    expect(
      isLevenshteinFrame(
        levenshteinFrame(snapshot({ candidates: { delete: 1, insert: 1, diag: 1, diagOp: "x" } })),
      ),
    ).toBe(false);
  });

  it("отвергает source не из отдельных rune", () => {
    expect(
      isLevenshteinFrame(levenshteinFrame(snapshot({ source: ["ca", "t"] }))),
    ).toBe(false);
  });
});

describe("renderFrame: kind=\"levenshtein\"", () => {
  it("рисует исходную таблицу с неизвестными ячейками", () => {
    const { ok, explanationEl, containerEl } = renderToDOM(
      levenshteinFrame(snapshot(), "стартовое пояснение"),
    );
    expect(ok).toBe(true);
    expect(explanationEl.textContent).toBe("стартовое пояснение");

    expect(containerEl.querySelector(".levenshtein")).not.toBeNull();
    expect(containerEl.querySelector(".levenshtein-phase")?.textContent).toContain(
      "базовые случаи",
    );
    expect(containerEl.querySelector(".levenshtein-mode")?.textContent).toBe(
      "Источник: cat → цель: cut",
    );
    expect(containerEl.querySelectorAll(".levenshtein-cell")).toHaveLength(16);
    expect(containerEl.querySelectorAll(".levenshtein-cell.unknown")).toHaveLength(16);
    expect(
      containerEl.querySelector('.levenshtein-cell[data-i="3"][data-j="3"]')?.textContent,
    ).toBe("·");
    expect(containerEl.querySelector(".levenshtein-cell.active")).toBeNull();
    expect(containerEl.querySelector(".levenshtein-candidates")).toBeNull();
    expect(containerEl.querySelector(".levenshtein-path")).toBeNull();
    expect(containerEl.querySelector(".levenshtein-result")).toBeNull();
  });

  it("рисует активную ячейку, кандидатов и выбранную операцию", () => {
    const table = makeTable(
      [
        [0, 1, 2, 3],
        [1, 0, 0, 0],
        [0, 0, 0, 0],
        [0, 0, 0, 0],
      ],
      ["0,0", "0,1", "0,2", "0,3", "1,0", "1,1"],
    );
    const { containerEl } = renderToDOM(
      levenshteinFrame(
        snapshot({
          table,
          phase: "fill",
          active: { i: 1, j: 1 },
          candidates: { delete: 2, insert: 2, diag: 0, diagOp: "match" },
          chosen: "match",
        }),
      ),
    );

    const active = containerEl.querySelector<HTMLTableCellElement>(
      '.levenshtein-cell[data-i="1"][data-j="1"]',
    );
    expect(active?.classList.contains("known")).toBe(true);
    expect(active?.classList.contains("active")).toBe(true);
    expect(active?.textContent).toBe("0");
    expect(active?.dataset.known).toBe("true");
    expect(active?.dataset.value).toBe("0");

    const unknown = containerEl.querySelector<HTMLTableCellElement>(
      '.levenshtein-cell[data-i="3"][data-j="3"]',
    );
    expect(unknown?.classList.contains("unknown")).toBe(true);
    expect(unknown?.textContent).toBe("·");

    const candidates = containerEl.querySelector<HTMLElement>(".levenshtein-candidates");
    expect(candidates?.dataset.delete).toBe("2");
    expect(candidates?.dataset.insert).toBe("2");
    expect(candidates?.dataset.diag).toBe("0");
    expect(candidates?.dataset.diagOp).toBe("match");
    expect(candidates?.textContent).toContain("удаление 2");
    expect(candidates?.textContent).toContain("диагональ 0");

    expect(containerEl.querySelector(".levenshtein-chosen")?.textContent).toContain(
      "совпадение",
    );
  });

  it("рисует путь обратного прохода и подсвечивает его ячейки", () => {
    const { containerEl } = renderToDOM(
      levenshteinFrame(
        snapshot({
          phase: "backtrack",
          active: { i: 3, j: 3 },
          chosen: "match",
          path: [
            { i: 3, j: 3, op: "match", a: "t", b: "t", nextI: 2, nextJ: 2 },
            { i: 2, j: 2, op: "replace", a: "a", b: "u", nextI: 1, nextJ: 1 },
            { i: 1, j: 1, op: "match", a: "c", b: "c", nextI: 0, nextJ: 0 },
          ],
        }),
      ),
    );

    const path = containerEl.querySelector<HTMLElement>(".levenshtein-path");
    expect(path?.textContent).toContain("(3,3) → (2,2) → (1,1) → (0,0)");
    expect(path?.textContent).toContain("замена a→u");

    for (const [i, j] of [
      [3, 3],
      [2, 2],
      [1, 1],
      [0, 0],
    ]) {
      expect(
        containerEl
          .querySelector(`.levenshtein-cell[data-i="${i}"][data-j="${j}"]`)
          ?.classList.contains("path"),
      ).toBe(true);
    }
  });

  it("рисует итоговые расстояние и edit script", () => {
    const { containerEl } = renderToDOM(
      levenshteinFrame(
        snapshot({
          phase: "result",
          distance: 1,
          script: [
            { op: "match", a: "c", b: "c" },
            { op: "replace", a: "a", b: "u" },
            { op: "match", a: "t", b: "t" },
          ],
        }),
      ),
    );

    const result = containerEl.querySelector<HTMLElement>(".levenshtein-result");
    expect(result?.dataset.distance).toBe("1");
    expect(result?.textContent).toBe("Расстояние: 1");

    const script = containerEl.querySelector<HTMLElement>(".levenshtein-script");
    expect(script?.textContent).toContain("замена a→u");
    expect(script?.textContent).toContain("совпадение");
  });
});
