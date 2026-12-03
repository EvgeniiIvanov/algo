// Тест шва фронта (docs/SPEC.md): рендер кадров kind="heap" — снимки
// зеркалят серверные кадры (visual/render/heap.go): внутренний массив и
// полное бинарное дерево с индексами, активный шаг, сравнение, обмен,
// sift up/sift down и извлечённый минимум. Пустая куча рисуется явным
// маркером. DOM ниже публичного renderer-интерфейса не проверяем.
import { describe, expect, it } from "vitest";
import { isHeapFrame, renderFrame } from "../src/render";
import type { Frame, HeapPair, HeapSnapshot } from "../src/types";
import { makeFrame, renderToDOM } from "./renderTestHelpers";

/** Пара (priority, value) снимка. */
function pair(priority: number, value: number): HeapPair {
  return { priority, value };
}

/** Собрать снимок кучи из массива пар с согласованным деревом. */
function heapSnapshot(items: HeapPair[], overrides: Partial<HeapSnapshot> = {}): HeapSnapshot {
  return {
    items: items.map((item, index) => ({ index, ...item })),
    tree: items.map((item, index) => ({
      index,
      ...item,
      parent: index > 0 ? Math.floor((index - 1) / 2) : -1,
      left: 2 * index + 1 < items.length ? 2 * index + 1 : -1,
      right: 2 * index + 2 < items.length ? 2 * index + 2 : -1,
      depth: (() => {
        let depth = 0;
        for (let p = index; p > 0; p = Math.floor((p - 1) / 2)) depth++;
        return depth;
      })(),
    })),
    active: -1,
    phase: "",
    compare: null,
    swap: null,
    extracted: null,
    operation: "",
    ...overrides,
  };
}

/** Кадр kind="heap" с типизированным снимком. */
function heapFrame(data: HeapSnapshot, explanation = "пояснение шага"): Frame {
  return makeFrame("heap", data, explanation);
}

/** Ячейка массива по индексу. */
function heapCell(containerEl: HTMLElement, index: number): HTMLDivElement | null {
  return containerEl.querySelector<HTMLDivElement>(`.heap-cell[data-index="${index}"]`);
}

/** Узел дерева по индексу. */
function heapTreeNode(containerEl: HTMLElement, index: number): HTMLDivElement | null {
  return containerEl.querySelector<HTMLDivElement>(`.heap-tree-node[data-index="${index}"]`);
}

describe("isHeapFrame: снимки кучи", () => {
  it("принимает исходную пустую кучу", () => {
    expect(isHeapFrame(heapFrame(heapSnapshot([])))).toBe(true);
  });

  it("принимает непустые кадры вставки, сравнения и обмена", () => {
    const items = [pair(3, 2), pair(5, 1), pair(8, 3), pair(1, 4)];
    expect(
      isHeapFrame(
        heapFrame(
          heapSnapshot(items, {
            active: 3,
            phase: "sift-up",
            compare: { a: 3, b: 1, itemA: pair(1, 4), itemB: pair(5, 1), less: true },
            operation: "сравнение индексов 3 и 1",
          }),
        ),
      ),
    ).toBe(true);

    // Снимок обмена — состояние после обмена: значения переехали местами.
    const afterSwap = [pair(3, 2), pair(1, 4), pair(8, 3), pair(5, 1)];
    expect(
      isHeapFrame(
        heapFrame(
          heapSnapshot(afterSwap, {
            active: 1,
            phase: "sift-down",
            swap: { a: 1, b: 0, itemA: pair(3, 2), itemB: pair(1, 4) },
            extracted: pair(2, 9),
            operation: "обмен 1 ↔ 0",
          }),
        ),
      ),
    ).toBe(true);
  });

  it("отвергает рассогласованные массив и дерево", () => {
    const snap = heapSnapshot([pair(1, 1), pair(2, 2)]);
    const brokenTree = {
      ...snap,
      tree: [snap.tree[0]],
    } as unknown as HeapSnapshot;
    expect(isHeapFrame(heapFrame(brokenTree))).toBe(false);

    const brokenChild = {
      ...snap,
      tree: [{ ...snap.tree[0], left: 9 }, snap.tree[1]],
    } as unknown as HeapSnapshot;
    expect(isHeapFrame(heapFrame(brokenChild))).toBe(false);

    const brokenIndex = {
      ...snap,
      items: [{ index: 1, ...pair(1, 1) }, { index: 1, ...pair(2, 2) }],
    } as unknown as HeapSnapshot;
    expect(isHeapFrame(heapFrame(brokenIndex))).toBe(false);
  });

  it("отвергает активный индекс, фазу и compare вне контракта", () => {
    const snap = heapSnapshot([pair(1, 1)]);
    expect(isHeapFrame(heapFrame({ ...snap, active: 1 }))).toBe(false);
    expect(isHeapFrame(heapFrame({ ...snap, active: -2 }))).toBe(false);
    expect(isHeapFrame(heapFrame({ ...snap, phase: "sift" as HeapSnapshot["phase"] }))).toBe(false);
    expect(
      isHeapFrame(
        heapFrame({
          ...snap,
          compare: { a: 0, b: 1, itemA: pair(1, 1), itemB: pair(2, 2), less: false },
        }),
      ),
    ).toBe(false);
    expect(
      isHeapFrame(
        heapFrame({
          ...snap,
          compare: { a: 0, b: 0, itemA: pair(2, 2), itemB: pair(1, 1), less: false },
        }),
      ),
    ).toBe(false);
  });

  it("отвергает swap, не отражающий обмен, и одновременно compare+swap", () => {
    const snap = heapSnapshot([pair(1, 1), pair(2, 2)]);
    expect(
      isHeapFrame(
        heapFrame({
          ...snap,
          swap: { a: 0, b: 1, itemA: pair(1, 1), itemB: pair(2, 2) },
        }),
      ),
    ).toBe(false);
    expect(
      isHeapFrame(
        heapFrame({
          ...snap,
          compare: { a: 0, b: 1, itemA: pair(1, 1), itemB: pair(2, 2), less: true },
          swap: { a: 0, b: 1, itemA: pair(1, 1), itemB: pair(2, 2) },
        }),
      ),
    ).toBe(false);
  });

  it("отвергает кривые extracted и отсутствующее поле extracted", () => {
    const snap = heapSnapshot([pair(1, 1)]);
    const missing = {
      ...snap,
      extracted: undefined,
    } as unknown as HeapSnapshot;
    expect(isHeapFrame(heapFrame(missing))).toBe(false);
    const bad = {
      ...snap,
      extracted: { priority: 1.5, value: 0 },
    } as unknown as HeapSnapshot;
    expect(isHeapFrame(heapFrame(bad))).toBe(false);
  });
});

describe("renderFrame: пустая куча", () => {
  it("рисует исходную пустую кучу маркером и без ячеек", () => {
    const { ok, explanationEl, containerEl } = renderToDOM(
      heapFrame(heapSnapshot([]), "Min-куча: на входе 0 элемент(ов)"),
    );
    expect(ok).toBe(true);
    expect(explanationEl.textContent).toContain("Min-куча");
    expect(containerEl.querySelector(".operation")?.textContent).toBe("Исходное состояние");
    expect(containerEl.querySelector(".heap-empty")?.textContent).toBe("Куча пустая");
    expect(containerEl.querySelectorAll(".heap-cell")).toHaveLength(0);
    expect(containerEl.querySelectorAll(".heap-tree-node")).toHaveLength(0);
    // Пустые поля шага не рисуются.
    expect(containerEl.querySelector(".heap-phase")).toBeNull();
    expect(containerEl.querySelector(".heap-extracted")).toBeNull();
    expect(containerEl.querySelector(".heap-compare")).toBeNull();
    expect(containerEl.querySelector(".heap-swap")).toBeNull();
  });

  it("после последнего извлечения пустая куча сохраняет извлечённый минимум", () => {
    const { containerEl } = renderToDOM(
      heapFrame(
        heapSnapshot([], {
          phase: "pop",
          extracted: pair(1, 4),
          operation: "извлечение (1, 4)",
        }),
        "Извлекаем минимум (1, 4): куча опустела",
      ),
    );
    expect(containerEl.querySelector(".heap-empty")?.textContent).toBe("Куча пустая");
    expect(containerEl.querySelector(".heap-extracted")?.textContent).toBe(
      "Извлечён минимум: 1: 4",
    );
    expect(containerEl.querySelector(".heap-extracted")?.getAttribute("data-value")).toBe("4");
    expect(containerEl.querySelector(".heap-phase")?.getAttribute("data-phase")).toBe("pop");
  });
});

describe("renderFrame: массив и дерево", () => {
  it("рисует все элементы массива и все узлы дерева с индексами", () => {
    const items = [pair(3, 2), pair(5, 1), pair(8, 3), pair(1, 4)];
    const { containerEl } = renderToDOM(heapFrame(heapSnapshot(items)));
    expect(containerEl.querySelectorAll(".heap-cell")).toHaveLength(4);
    expect(containerEl.querySelectorAll(".heap-tree-node")).toHaveLength(4);
    for (let i = 0; i < items.length; i++) {
      expect(heapCell(containerEl, i)?.getAttribute("data-priority")).toBe(
        String(items[i].priority),
      );
      expect(heapCell(containerEl, i)?.textContent).toContain(`#${i}`);
      expect(heapTreeNode(containerEl, i)?.textContent).toContain(`#${i}`);
    }
    // Дерево и массив показывают одни и те же пары.
    expect(heapCell(containerEl, 0)?.textContent).toContain("3: 2");
    expect(heapTreeNode(containerEl, 0)?.textContent).toContain("3: 2");
  });

  it("подсвечивает активный индекс, сравниваемую пару и фазу sift up", () => {
    const items = [pair(3, 2), pair(5, 1), pair(8, 3), pair(1, 4)];
    const { containerEl } = renderToDOM(
      heapFrame(
        heapSnapshot(items, {
          active: 3,
          phase: "sift-up",
          compare: { a: 3, b: 1, itemA: pair(1, 4), itemB: pair(5, 1), less: true },
          operation: "сравнение индексов 3 и 1",
        }),
      ),
    );
    expect(heapCell(containerEl, 3)?.classList.contains("active")).toBe(true);
    expect(heapCell(containerEl, 3)?.classList.contains("compare")).toBe(true);
    expect(heapCell(containerEl, 1)?.classList.contains("compare")).toBe(true);
    expect(heapCell(containerEl, 0)?.classList.contains("compare")).toBe(false);
    expect(containerEl.querySelector(".heap-phase")?.textContent).toBe(
      "Фаза: просеивание вверх (sift up)",
    );
    expect(containerEl.querySelector(".heap-compare")?.textContent).toBe(
      "Сравнение индексов 3 и 1: 1: 4 меньше 5: 1",
    );
    expect(containerEl.querySelector(".operation")?.textContent).toBe(
      "Шаг: сравнение индексов 3 и 1",
    );
  });

  it("подсвечивает обмен и фазу sift down", () => {
    // Состояние после обмена: элементы 0 и 1 уже переставлены.
    const items = [pair(3, 2), pair(5, 1), pair(8, 3)];
    const { containerEl } = renderToDOM(
      heapFrame(
        heapSnapshot(items, {
          active: 0,
          phase: "sift-down",
          swap: { a: 0, b: 1, itemA: pair(5, 1), itemB: pair(3, 2) },
          operation: "обмен 0 ↔ 1",
        }),
      ),
    );
    expect(heapCell(containerEl, 0)?.classList.contains("swap")).toBe(true);
    expect(heapCell(containerEl, 1)?.classList.contains("swap")).toBe(true);
    expect(containerEl.querySelector(".heap-phase")?.textContent).toBe(
      "Фаза: просеивание вниз (sift down)",
    );
    expect(containerEl.querySelector(".heap-swap")?.textContent).toBe(
      "Обмен индексов 0 и 1: 5: 1 ↔ 3: 2",
    );
  });

  it("рисует извлечённый минимум отдельной строкой", () => {
    const items = [pair(3, 2), pair(5, 1)];
    const { containerEl } = renderToDOM(
      heapFrame(
        heapSnapshot(items, {
          phase: "pop",
          extracted: pair(1, 4),
          operation: "извлечение (1, 4)",
        }),
      ),
    );
    expect(containerEl.querySelector(".heap-extracted")?.textContent).toBe(
      "Извлечён минимум: 1: 4",
    );
    expect(containerEl.querySelector(".heap-extracted")?.getAttribute("data-priority")).toBe("1");
  });

  it("перерисовывает снимок целиком: подсветки не переживают кадр", () => {
    const items = [pair(3, 2), pair(5, 1)];
    const first = renderToDOM(
      heapFrame(heapSnapshot(items, { active: 0, phase: "sift-up" })),
    );
    expect(first.containerEl.querySelectorAll(".heap-cell.active")).toHaveLength(1);
    const replaced = renderFrame(
      heapFrame(heapSnapshot(items)),
      first.explanationEl,
      first.containerEl,
    );
    expect(replaced).toBe(true);
    expect(first.containerEl.querySelectorAll(".heap-cell.active")).toHaveLength(0);
    expect(first.containerEl.querySelectorAll(".heap-cell")).toHaveLength(2);
  });
});
