// Тупой рендерер кадра в DOM (ADR-0002):
// кадр самодостаточен, состояния между кадрами не накапливаем.
// На вход Frame — на выход мутация двух DOM-узлов (пояснение + контейнер).
//
// Поддерживаем kind="array" (бинарный поиск), kind="structure"
// (стек "stack", очередь "queue", список "list", односвязный список
// "linked-list" — узлы со стрелками next), kind="hash-table"
// (корзины с цепочками записей), kind="sort" (маршруты сортировок —
// bubble sort и далее), kind="tree" (бинарное дерево: обходы
// in-/pre-/post-order и по уровням level-order, а также кадры сценария
// BST — маркер order="bst" при пустых visited/queue), kind="trie"
// (префиксное дерево: произвольное ветвление, отметки конца слова,
// активный путь), kind="graph" (граф на круговой раскладке: рёбра,
// оба представления, путь рекурсии и посещённые вершины DFS) и
// kind="heap" (min-куча: внутренний массив и полное бинарное дерево,
// comparisons/swaps/sift up и sift down).
// Новые kind'ы — новая ветка без правок существующих.

import {
  KIND_ARRAY,
  KIND_DIJKSTRA,
  KIND_GRAPH,
  KIND_HASH_TABLE,
  KIND_HEAP,
  KIND_LEVENSHTEIN,
  KIND_SORT,
  KIND_STRUCTURE,
  KIND_TREE,
  KIND_TRIE,
  GRAPH_EDGE_STATES,
  GRAPH_VERTEX_COLORS,
  HEAP_PHASES,
  LEVENSHTEIN_PHASES,
  TRIE_EDGE_STATES,
  TRIE_RESULT_VALUES,
  type ArraySnapshot,
  type DijkstraEdgeCheck,
  type DijkstraHeapEntry,
  type DijkstraSnapshot,
  type Frame,
  type GraphEdgeCheck,
  type GraphSnapshot,
  type HashEntry,
  type HashEntryHighlight,
  type HashEntryRemoval,
  type HashTableSnapshot,
  type HeapCompareData,
  type HeapNodeData,
  type HeapPair,
  type HeapSnapshot,
  type HeapSwapData,
  type LevenshteinCandidates,
  type LevenshteinCell,
  type LevenshteinCellRef,
  type LevenshteinPathStep,
  type LevenshteinPhase,
  type LevenshteinScriptStep,
  type LevenshteinSnapshot,
  type SortHighlight,
  type SortRange,
  type SortSnapshot,
  type StructureSnapshot,
  type TreeSnapshot,
  type TreeNodeData,
  type TrieEdgeCheck,
  type TrieEdgeState,
  type TrieNodeData,
  type TrieResultValue,
  type TrieSnapshot,
} from "./types";

/** Внутренний помощник: бросает, если снимок не похож на снимок массива. */
function asArraySnapshot(data: unknown): ArraySnapshot {
  if (data === null || typeof data !== "object") {
    throw new Error("снимок не объект");
  }
  const obj = data as Record<string, unknown>;
  if (!Array.isArray(obj.values)) {
    throw new Error("снимок массива: поле values должно быть массивом");
  }
  for (const v of obj.values) {
    if (typeof v !== "number") {
      throw new Error("снимок массива: все elements.values — числа");
    }
  }
  for (const field of ["low", "high", "mid", "foundIndex"] as const) {
    if (typeof obj[field] !== "number" || !Number.isInteger(obj[field] as number)) {
      throw new Error(`снимок массива: поле ${field} должно быть целым числом`);
    }
  }
  return obj as unknown as ArraySnapshot;
}

/** Внутренний помощник: бросает, если снимок не похож на снимок структуры. */
function asStructureSnapshot(data: unknown): StructureSnapshot {
  if (data === null || typeof data !== "object") {
    throw new Error("снимок не объект");
  }
  const obj = data as Record<string, unknown>;
  if (typeof obj.structure !== "string") {
    throw new Error("снимок структуры: поле structure должно быть строкой");
  }
  if (
    typeof obj.capacity !== "number" ||
    !Number.isInteger(obj.capacity) ||
    obj.capacity < 0
  ) {
    throw new Error(
      "снимок структуры: поле capacity должно быть целым числом от 0: у фиксированных структур это заданная ёмкость, у списка — текущее число ячеек",
    );
  }
  if (!Array.isArray(obj.values)) {
    throw new Error("снимок структуры: поле values должно быть массивом");
  }
  for (const v of obj.values) {
    if (typeof v !== "number") {
      throw new Error("снимок структуры: все values — числа");
    }
  }
  if (!Array.isArray(obj.highlights)) {
    throw new Error("снимок структуры: поле highlights должно быть массивом");
  }
  for (const h of obj.highlights as unknown[]) {
    if (h === null || typeof h !== "object") {
      throw new Error("снимок структуры: подсветка должна быть объектом {index, role}");
    }
    const hl = h as Record<string, unknown>;
    if (typeof hl.index !== "number" || !Number.isInteger(hl.index)) {
      throw new Error("снимок структуры: поле index подсветки должно быть целым числом");
    }
    if (typeof hl.role !== "string") {
      throw new Error("снимок структуры: поле role подсветки должно быть строкой");
    }
  }
  if (typeof obj.top !== "number" || !Number.isInteger(obj.top)) {
    throw new Error("снимок структуры: поле top должно быть целым числом");
  }
  // Указатели очереди head/tail — опциональные: старые снимки стека их не несут.
  for (const field of ["head", "tail"] as const) {
    if (obj[field] !== undefined && (typeof obj[field] !== "number" || !Number.isInteger(obj[field]))) {
      throw new Error(`снимок структуры: поле ${field} должно быть целым числом`);
    }
  }
  if (typeof obj.operation !== "string") {
    throw new Error("снимок структуры: поле operation должно быть строкой");
  }
  // Согласованность по типу структуры: у списка (на слайсе и на ссылках)
  // ёмкость — это число существующих ячеек/узлов и обязана совпадать с
  // числом значений (пустых список не рисует); у stack/queue заданная
  // ёмкость положительна — их серверный контракт не допускает нулевого ряда.
  if (obj.structure === "list" || obj.structure === "linked-list") {
    if (obj.capacity !== obj.values.length) {
      throw new Error(
        "снимок списка: поле capacity должно совпадать с числом значений — пустых ячеек список не рисует",
      );
    }
  } else if (obj.structure === "stack" || obj.structure === "queue") {
    if (obj.capacity === 0) {
      throw new Error(
        "снимок структуры: у stack и queue заданная ёмкость положительна — нулевой ряд не валиден",
      );
    }
  }
  return obj as unknown as StructureSnapshot;
}

/** Является ли кадр снимком массива с допустимыми полями. */
export function isArrayFrame(frame: Frame): boolean {
  if (frame.kind !== KIND_ARRAY) return false;
  try {
    asArraySnapshot(frame.data);
    return true;
  } catch {
    return false;
  }
}

/** Является ли кадр снимком линейной структуры с допустимыми полями. */
export function isStructureFrame(frame: Frame): boolean {
  if (frame.kind !== KIND_STRUCTURE) return false;
  try {
    asStructureSnapshot(frame.data);
    return true;
  } catch {
    return false;
  }
}

/** Внутренний помощник: бросает, если снимок не похож на снимок хеш-таблицы. */
function asHashTableSnapshot(data: unknown): HashTableSnapshot {
  if (data === null || typeof data !== "object") {
    throw new Error("снимок не объект");
  }
  const obj = data as Record<string, unknown>;
  if (typeof obj.bucketCount !== "number" || !Number.isInteger(obj.bucketCount) || obj.bucketCount < 1) {
    throw new Error(
      "снимок хеш-таблицы: поле bucketCount должно быть положительным целым — нулевых таблиц не существует",
    );
  }
  if (!Array.isArray(obj.buckets) || obj.buckets.length !== obj.bucketCount) {
    throw new Error(
      "снимок хеш-таблицы: поле buckets должно быть массивом длины bucketCount — каждая корзина обязана присутствовать в кадре",
    );
  }
  for (const chain of obj.buckets) {
    if (!Array.isArray(chain)) {
      throw new Error("снимок хеш-таблицы: каждая корзина — массив записей");
    }
    for (const e of chain) {
      if (e === null || typeof e !== "object") {
        throw new Error("снимок хеш-таблицы: запись должна быть объектом {key, value}");
      }
      const entry = e as Record<string, unknown>;
      for (const field of ["key", "value"] as const) {
        if (typeof entry[field] !== "number" || !Number.isInteger(entry[field])) {
          throw new Error(`снимок хеш-таблицы: поле ${field} записи должно быть целым числом`);
        }
      }
    }
  }
  if (typeof obj.highlightBucket !== "number" || !Number.isInteger(obj.highlightBucket)) {
    throw new Error("снимок хеш-таблицы: поле highlightBucket должно быть целым числом");
  }
  if (obj.highlightBucket < -1 || obj.highlightBucket >= obj.bucketCount) {
    throw new Error(
      "снимок хеш-таблицы: highlightBucket вне диапазона корзин (0..bucketCount-1, -1 — нет выбора)",
    );
  }
  if (!Array.isArray(obj.highlights)) {
    throw new Error("снимок хеш-таблицы: поле highlights должно быть массивом");
  }
  for (const h of obj.highlights) {
    if (h === null || typeof h !== "object") {
      throw new Error("снимок хеш-таблицы: подсветка должна быть объектом {bucket, position, role}");
    }
    const hl = h as HashEntryHighlight;
    if (typeof hl.bucket !== "number" || !Number.isInteger(hl.bucket)) {
      throw new Error("снимок хеш-таблицы: поле bucket подсветки должно быть целым числом");
    }
    if (typeof hl.position !== "number" || !Number.isInteger(hl.position)) {
      throw new Error("снимок хеш-таблицы: поле position подсветки должно быть целым числом");
    }
    if (typeof hl.role !== "string") {
      throw new Error("снимок хеш-таблицы: поле role подсветки должно быть строкой");
    }
  }
  // Надгробия шага: удалённые записи на бывших позициях (не входят в
  // buckets — иначе живой снимок был бы искажён). Отсутствие поля — ошибка:
  // снимок от рендерера всегда несёт массив, пусть и пустой.
  if (!Array.isArray(obj.removed)) {
    throw new Error(
      "снимок хеш-таблицы: поле removed должно быть массивом надгробий (пустым, если шаг без удаления)",
    );
  }
  for (const item of obj.removed) {
    if (item === null || typeof item !== "object") {
      throw new Error("снимок хеш-таблицы: надгробие должно быть объектом {bucket, position, key, value}");
    }
    const gone = item as Record<string, unknown>;
    for (const field of ["bucket", "position", "key", "value"] as const) {
      if (typeof gone[field] !== "number" || !Number.isInteger(gone[field])) {
        throw new Error(`снимок хеш-таблицы: поле ${field} надгробия должно быть целым числом`);
      }
    }
    // bucket ведёт в массив корзин рендера: вне диапазона он рисовать не может.
    const removal = item as HashEntryRemoval;
    if (removal.bucket < 0 || removal.bucket >= obj.bucketCount) {
      throw new Error(
        "снимок хеш-таблицы: поле bucket надгробия вне диапазона корзин (0..bucketCount-1)",
      );
    }
  }
  let entries = 0;
  for (const chain of obj.buckets as unknown[][]) {
    entries += chain.length;
  }
  if (obj.entryCount !== entries) {
    throw new Error(
      "снимок хеш-таблицы: поле entryCount должно совпадать с числом записей во всех цепочках",
    );
  }
  if (typeof obj.operation !== "string") {
    throw new Error("снимок хеш-таблицы: поле operation должно быть строкой");
  }
  return obj as unknown as HashTableSnapshot;
}

/** Является ли кадр снимком хеш-таблицы с допустимыми полями. */
export function isHashTableFrame(frame: Frame): boolean {
  if (frame.kind !== KIND_HASH_TABLE) return false;
  try {
    asHashTableSnapshot(frame.data);
    return true;
  } catch {
    return false;
  }
}

/** Внутренний помощник: бросает, если снимок не похож на снимок сортировки. */
function asSortSnapshot(data: unknown): SortSnapshot {
  if (data === null || typeof data !== "object") {
    throw new Error("снимок не объект");
  }
  const obj = data as Record<string, unknown>;
  if (!Array.isArray(obj.values)) {
    throw new Error("снимок сортировки: поле values должно быть массивом");
  }
  for (const v of obj.values) {
    if (typeof v !== "number") {
      throw new Error("снимок сортировки: все values — числа");
    }
  }
  if (!Array.isArray(obj.highlights)) {
    throw new Error("снимок сортировки: поле highlights должно быть массивом");
  }
  for (const h of obj.highlights as unknown[]) {
    if (h === null || typeof h !== "object") {
      throw new Error("снимок сортировки: подсветка должна быть объектом {index, role}");
    }
    const hl = h as Record<string, unknown>;
    if (typeof hl.index !== "number" || !Number.isInteger(hl.index)) {
      throw new Error("снимок сортировки: поле index подсветки должно быть целым числом");
    }
    if (typeof hl.role !== "string") {
      throw new Error("снимок сортировки: поле role подсветки должно быть строкой");
    }
  }
  // Подсветка ведёт в массив рендера: индекс вне диапазона рисовать нечем.
  for (const hl of obj.highlights as SortHighlight[]) {
    if (hl.index < 0 || hl.index >= obj.values.length) {
      throw new Error(
        "снимок сортировки: индекс подсветки вне диапазона массива (0..values.length-1)",
      );
    }
  }
  if (typeof obj.operation !== "string") {
    throw new Error("снимок сортировки: поле operation должно быть строкой");
  }
  // Состояние вставки insertion sort: «дырка» — валидный индекс массива
  // или -1 (шага без дырки); ключ — значение, осмысленное при дырке.
  // Допустимы ровно две формы снимка: старый без обоих полей (кадры
  // bubble/selection и кадры до тикета 21 — нормализуются к шагу без
  // вставки, чтобы код рендера видел поля явно) и новый с обоими полями.
  // Частичная пара (только gap или только key) — искажённый снимок,
  // как и присутствующие кривые значения.
  const hasGap = obj.gap !== undefined;
  const hasKey = obj.key !== undefined;
  if (hasGap !== hasKey) {
    throw new Error(
      "снимок сортировки: поля gap и key идут парой — частичное состояние вставки не читается",
    );
  }
  let gap = -1;
  if (hasGap) {
    if (
      typeof obj.gap !== "number" ||
      !Number.isInteger(obj.gap) ||
      obj.gap < -1 ||
      obj.gap >= (obj.values as number[]).length
    ) {
      throw new Error(
        "снимок сортировки: поле gap должно быть индексом «дырки» вставки (-1 или позиция в массиве)",
      );
    }
    gap = obj.gap;
  }
  let key = 0;
  if (hasKey) {
    if (typeof obj.key !== "number" || !Number.isInteger(obj.key)) {
      throw new Error(
        "снимок сортировки: поле key должно быть целым числом (значение удерживаемого ключа; игнорируется при gap = -1)",
      );
    }
    key = obj.key;
  }
  // Нормализованный снимок: gap/key заданы явно — рендер не различает
  // старые и новые кадры.
  // Активные диапазоны сортировок: старый снимок без поля читается как
  // пустой список; кривые значения — ошибка.
  let ranges: SortRange[] = [];
  if (obj.ranges !== undefined) {
    if (!Array.isArray(obj.ranges)) {
      throw new Error("снимок сортировки: поле ranges должно быть массивом активных диапазонов");
    }
    ranges = (obj.ranges as unknown[]).map((r) => {
      if (r === null || typeof r !== "object") {
        throw new Error("снимок сортировки: активный диапазон должен быть объектом {lo, hi, mid?}");
      }
      const rg = r as Record<string, unknown>;
      for (const field of ["lo", "hi"] as const) {
        if (typeof rg[field] !== "number" || !Number.isInteger(rg[field])) {
          throw new Error(`снимок сортировки: поле ${field} активного диапазона должно быть целым числом`);
        }
      }
      const range = rg as unknown as SortRange;
      if (range.lo < 0 || range.hi > (obj.values as number[]).length || range.lo >= range.hi) {
        throw new Error(
          "снимок сортировки: активный диапазон должен быть непустым отрезком внутри массива",
        );
      }
      // Граница половин mid несёт только merge sort; у partition quicksort
      // её нет — поле отсутствует. Если mid задан, он обязан делить
      // диапазон на непустые части.
      if (range.mid !== undefined) {
        if (typeof range.mid !== "number" || !Number.isInteger(range.mid)) {
          throw new Error(
            "снимок сортировки: поле mid активного диапазона должно быть целым числом",
          );
        }
        if (range.mid <= range.lo || range.mid >= range.hi) {
          throw new Error(
            "снимок сортировки: граница половин mid должна делить активный диапазон на непустые части",
          );
        }
      }
      return range;
    });
  }
  return { ...obj, gap, key, ranges } as unknown as SortSnapshot;
}

/** Является ли кадр снимком сортировки с допустимыми полями. */
export function isSortFrame(frame: Frame): boolean {
  if (frame.kind !== KIND_SORT) return false;
  try {
    asSortSnapshot(frame.data);
    return true;
  } catch {
    return false;
  }
}

/**
 * Ветка kind="tree": бинарное дерево (обходы in/pre/post-order и
 * по уровням level-order, а также кадры сценария BST — снимок с
 * order="bst", пустыми visited/queue и подсветкой активного узла).
 * Полная топология redraw целиком (кадр самодостаточен), вложенная
 * структура: узел — ячейка со значением, потомки — ветки L и R ниже,
 * отступ растёт с глубиной. Подсветки: активный узел (activeId) —
 * класс active, посещённые — класс visited с номером позиции.
 * Идентификаторы — пути от корня в пределах одного кадра; кадр BST
 * после структурного изменения несёт новую топологию и корень, поэтому
 * рендер каждый раз строит дерево заново и не предполагает постоянства
 * идентификаторов между кадрами.
 */
function asTreeSnapshot(data: unknown): TreeSnapshot {
  if (data === null || typeof data !== "object") {
    throw new Error("снимок не объект");
  }
  const obj = data as Record<string, unknown>;
  if (typeof obj.order !== "string") {
    throw new Error("снимок дерева: поле order должно быть строкой");
  }
  if (!Array.isArray(obj.nodes)) {
    throw new Error("снимок дерева: поле nodes должно быть массивом");
  }
  const byId = new Map<string, unknown>();
  for (const n of obj.nodes) {
    if (n === null || typeof n !== "object") {
      throw new Error("снимок дерева: каждый узел — объект {id, value, leftId, rightId}");
    }
    const node = n as Record<string, unknown>;
    for (const field of ["id", "leftId", "rightId"] as const) {
      if (typeof node[field] !== "string") {
        throw new Error(`снимок дерева: поле ${field} узла должно быть строкой`);
      }
    }
    if (typeof node.value !== "number" || !Number.isInteger(node.value)) {
      throw new Error("снимок дерева: поле value узла должно быть целым числом");
    }
    if (byId.has(node.id as string)) {
      throw new Error("снимок дерева: идентификаторы узлов должны быть уникальными");
    }
    byId.set(node.id as string, n);
  }
  for (const n of obj.nodes as TreeNodeData[]) {
    for (const link of [n.leftId, n.rightId]) {
      if (link !== "" && !byId.has(link)) {
        throw new Error(
          `снимок дерева: узел ${n.id} ссылается на отсутствующего потомка ${link}`,
        );
      }
    }
  }
  if (typeof obj.rootId !== "string") {
    throw new Error("снимок дерева: поле rootId должно быть строкой");
  }
  if (typeof obj.activeId !== "string") {
    throw new Error("снимок дерева: поле activeId должно быть строкой");
  }
  if (obj.activeId !== "" && !byId.has(obj.activeId)) {
    throw new Error(
      "снимок дерева: activeId должен быть идентификатором узла дерева",
    );
  }
  if (!Array.isArray(obj.visited)) {
    throw new Error("снимок дерева: поле visited должно быть массивом");
  }
  for (const v of obj.visited) {
    if (v === null || typeof v !== "object") {
      throw new Error("снимок дерева: посещение должно быть объектом {id, position}");
    }
    const visit = v as Record<string, unknown>;
    if (typeof visit.id !== "string" || !byId.has(visit.id)) {
      throw new Error(
        "снимок дерева: поле id посещения должно быть идентификатором узла дерева",
      );
    }
    if (
      typeof visit.position !== "number" ||
      !Number.isInteger(visit.position) ||
      visit.position < 1
    ) {
      throw new Error(
        "снимок дерева: поле position посещения должно быть положительным целым",
      );
    }
  }
  if (typeof obj.operation !== "string") {
    throw new Error("снимок дерева: поле operation должно быть строкой");
  }
  // Очередь level-order: необязательное поле (старые снимки без него
  // читаются как [], как ranges у сортировок), непустой список обязан
  // состоять из идентификаторов узлов дерева от головы к хвосту.
  if (obj.queue === undefined) {
    obj.queue = [];
  }
  if (!Array.isArray(obj.queue)) {
    throw new Error("снимок дерева: поле queue должно быть массивом идентификаторов узлов");
  }
  for (const id of obj.queue) {
    if (typeof id !== "string") {
      throw new Error("снимок дерева: поле queue должно быть массивом идентификаторов узлов");
    }
    if (!byId.has(id)) {
      throw new Error(
        `снимок дерева: очередь ссылается на отсутствующий узел ${id}`,
      );
    }
  }
  return obj as unknown as TreeSnapshot;
}

/** Является ли кадр снимком дерева с допустимыми полями. */
export function isTreeFrame(frame: Frame): boolean {
  if (frame.kind !== KIND_TREE) return false;
  try {
    asTreeSnapshot(frame.data);
    return true;
  } catch {
    return false;
  }
}

/**
 * Ветка kind="trie": снимок префиксного дерева сценария Trie
 * (зеркало render.TrieSnapshot). Идентификаторы узлов — frame-local
 * пути от корня по rune-меткам рёбер в каноническом кодировании
 * ("root" для корня, далее по сегменту на руну — "U+" и hex-код руны
 * в верхнем регистре минимальной ширины 4, разделитель "/", например
 * "root/U+043F/U+0440"); межкадровая стабильность не обещается,
 * L/R-контракт бинарного NodeID не переиспользуется. Отсутствующий
 * потомок (missing) в топологии не живёт и идентификатора не имеет:
 * попытка видна через edgeCheck.
 */

/** Сегмент пути по руне: "U+" и hex-код в верхнем регистре минимальной ширины 4. */
const TRIE_ID_SEGMENT = /^U\+[0-9A-F]{4,}$/;

/** Код — валидный Unicode scalar value (не surrogate, не за U+10FFFF). */
function isScalarValue(code: number): boolean {
  return (
    Number.isInteger(code) &&
    code >= 0 &&
    code <= 0x10ffff &&
    !(code >= 0xd800 && code <= 0xdfff)
  );
}

/**
 * Идентификатор узла Trie каноничен: "root" плюс сегменты U+XXXX на руну —
 * hex в верхнем регистре минимальной ширины 4, как его печатает сервер
 * ("/U+%04X"). Не-минимальные записи с лишними ведущими нулями (например
 * "U+00041" вместо "U+0041") канонической меткой руны не являются.
 */
function isTrieNodeId(id: string): boolean {
  const parts = id.split("/");
  if (parts[0] !== "root") return false;
  for (const segment of parts.slice(1)) {
    if (!TRIE_ID_SEGMENT.test(segment)) return false;
    const hex = segment.slice(2);
    const code = parseInt(hex, 16);
    if (!isScalarValue(code)) return false; // surrogate-половины не метки рун
    if (code.toString(16).toUpperCase().padStart(4, "0") !== hex) return false;
  }
  return true;
}

/**
 * Проверка ребра: null или объект {rune, state} — rune ровно одна руна.
 * null — честный null кадра без проверки ребра, а не каст.
 */
function asTrieEdgeCheck(value: unknown): TrieEdgeCheck | null {
  if (value === null) return null;
  if (typeof value !== "object") {
    throw new Error(
      "снимок Trie: поле edgeCheck должно быть null или объектом {rune, state}",
    );
  }
  const check = value as Record<string, unknown>;
  if (typeof check.rune !== "string" || Array.from(check.rune).length !== 1) {
    throw new Error(
      "снимок Trie: поле edgeCheck.rune — строка ровно из одной руны (Unicode scalar value)",
    );
  }
  const code = check.rune.codePointAt(0) as number;
  if (!isScalarValue(code)) {
    throw new Error(
      "снимок Trie: поле edgeCheck.rune — одиночная UTF-16 surrogate не является Unicode scalar value",
    );
  }
  if (typeof check.state !== "string" || !(TRIE_EDGE_STATES as readonly string[]).includes(check.state)) {
    // Значения допустимых состояний — из централизованного множества
    // (types.ts), чтобы сообщение не разошлось с валидацией.
    throw new Error(
      `снимок Trie: поле edgeCheck.state — одно из ${TRIE_EDGE_STATES.join(", ")}`,
    );
  }
  return check as unknown as TrieEdgeCheck;
}

/** Внутренний помощник: бросает, если снимок не похож на снимок Trie. */
function asTrieSnapshot(data: unknown): TrieSnapshot {
  if (data === null || typeof data !== "object") {
    throw new Error("снимок не объект");
  }
  const obj = data as Record<string, unknown>;
  if (!Array.isArray(obj.nodes)) {
    throw new Error("снимок Trie: поле nodes должно быть массивом");
  }
  const byId = new Map<string, TrieNodeData>();
  for (const n of obj.nodes) {
    if (n === null || typeof n !== "object") {
      throw new Error("снимок Trie: каждый узел — объект {id, isEnd, children}");
    }
    const node = n as Record<string, unknown>;
    if (typeof node.id !== "string") {
      throw new Error("снимок Trie: поле id узла должно быть строкой");
    }
    if (!isTrieNodeId(node.id)) {
      throw new Error(
        `снимок Trie: идентификатор узла ${node.id} не канонический путь от корня по рунам (root/U+XXXX, hex в верхнем регистре минимальной ширины 4)`,
      );
    }
    if (typeof node.isEnd !== "boolean") {
      throw new Error("снимок Trie: поле isEnd узла должно быть булевым");
    }
    if (!Array.isArray(node.children)) {
      throw new Error("снимок Trie: поле children узла должно быть массивом");
    }
    for (const c of node.children) {
      if (typeof c !== "string") {
        throw new Error("снимок Trie: каждый потомок — идентификатор-строка");
      }
    }
    if (byId.has(node.id)) {
      throw new Error("снимок Trie: идентификаторы узлов должны быть уникальными");
    }
    byId.set(node.id, node as unknown as TrieNodeData);
  }
  // Согласованность топологии: каждый потомок существует, встречается у
  // родителя один раз и продолжает путь родителя по руне.
  for (const node of byId.values()) {
    const seen = new Set<string>();
    for (const childId of node.children) {
      const child = byId.get(childId);
      if (child === undefined) {
        throw new Error(
          `снимок Trie: узел ${node.id} ссылается на отсутствующего потомка ${childId}`,
        );
      }
      if (!childId.startsWith(`${node.id}/U+`)) {
        throw new Error(
          `снимок Trie: узел ${childId} в children узла ${node.id} не продолжение его пути`,
        );
      }
      if (seen.has(childId)) {
        throw new Error(
          `снимок Trie: потомок ${childId} перечислен в children узла ${node.id} дважды`,
        );
      }
      seen.add(childId);
    }
  }
  if (typeof obj.rootId !== "string") {
    throw new Error("снимок Trie: поле rootId должно быть строкой");
  }
  if (!byId.has(obj.rootId)) {
    throw new Error("снимок Trie: rootId должен быть идентификатором узла дерева");
  }
  if (!Array.isArray(obj.activePath)) {
    throw new Error("снимок Trie: поле activePath должно быть массивом");
  }
  // Активный путь — цепочка существующих узлов от корня по рёбрам children:
  // при missing он останавливается у родителя отсутствующего ребра.
  let prev: string | null = null;
  for (const id of obj.activePath) {
    if (typeof id !== "string" || !byId.has(id)) {
      throw new Error(
        "снимок Trie: активный путь состоит из идентификаторов узлов дерева",
      );
    }
    if (prev === null) {
      if (id !== obj.rootId) {
        throw new Error("снимок Trie: активный путь начинается с корня");
      }
    } else {
      const parent = byId.get(prev) as TrieNodeData;
      if (!parent.children.includes(id)) {
        throw new Error(
          `снимок Trie: активный путь ${id} не продолжение пути ${prev} по рёбрам`,
        );
      }
    }
    prev = id;
  }
  // edgeCheck валидируем по месту и не переписываем поле входного снимка:
  // кадр — данные сервера, рендер их не мутирует.
  asTrieEdgeCheck(obj.edgeCheck);
  if (
    obj.result !== null &&
    (typeof obj.result !== "string" ||
      !(TRIE_RESULT_VALUES as readonly string[]).includes(obj.result))
  ) {
    // Значения допустимых итогов — из централизованного множества
    // (types.ts), чтобы сообщение не разошлось с валидацией.
    throw new Error(
      `снимок Trie: поле result должно быть null или одним из значений закрытого множества (${TRIE_RESULT_VALUES.join(", ")})`,
    );
  }
  if (typeof obj.operation !== "string") {
    throw new Error("снимок Trie: поле operation должно быть строкой");
  }
  return obj as unknown as TrieSnapshot;
}

/** Является ли кадр снимком Trie с допустимыми полями. */
export function isTrieFrame(frame: Frame): boolean {
  if (frame.kind !== KIND_TRIE) return false;
  try {
    asTrieSnapshot(frame.data);
    return true;
  } catch {
    return false;
  }
}

/**
 * Ветка kind="tree": рисует полное дерево одним вложенным блоком.
 * Корень сверху, ветки L и R с отступами — форма читается глазами;
 * активный узел — класс active, посещённые — visited с номером позиции
 * (метка data.position). Пустое дерево рисуется пустым маркером.
 * Непустая очередь level-order рисуется рядом: ячейки в FIFO-порядке,
 * голова — первая. Кадры BST (order="bst") рисуются тем же кодом:
 * дерево перестраивается из снимка целиком на каждом кадре, visited
 * и queue у них всегда пустые.
 */
function renderTree(snap: TreeSnapshot, containerEl: HTMLElement): void {
  const wrap = document.createElement("div");
  wrap.className = "tree";

  const caption = document.createElement("div");
  caption.className = "operation";
  caption.textContent =
    snap.operation === "" ? "Исходное состояние" : `Шаг: ${snap.operation}`;
  wrap.appendChild(caption);

  if (snap.rootId !== "") {
    const root = snap.nodes.find((n) => n.id === snap.rootId) as TreeNodeData;
    wrap.appendChild(treeNode(snap, root));
  } else {
    const empty = document.createElement("div");
    empty.className = "tree-node tree-empty";
    empty.textContent = "Дерево пустое";
    wrap.appendChild(empty);
  }

  if (snap.queue.length > 0) {
    wrap.appendChild(treeQueue(snap));
  }

  containerEl.replaceChildren(wrap);
}

/** FIFO-очередь обхода по уровням: ячейки от головы к хвосту, голова помечена. */
function treeQueue(snap: TreeSnapshot): HTMLElement {
  const wrap = document.createElement("div");
  wrap.className = "tree-queue";

  const label = document.createElement("div");
  label.className = "tree-queue-label";
  label.textContent = "Очередь (FIFO, голова — первая):";
  wrap.appendChild(label);

  const items = document.createElement("div");
  items.className = "tree-queue-items";
  snap.queue.forEach((id, i) => {
    const node = snap.nodes.find((n) => n.id === id) as TreeNodeData;
    const item = document.createElement("div");
    item.className = "cell tree-queue-item";
    item.dataset.id = id;
    item.textContent = String(node.value);
    if (i === 0) item.classList.add("tree-queue-head");
    items.appendChild(item);
  });
  wrap.appendChild(items);
  return wrap;
}

/** Построить DOM-блок одного узла с ветками L и R. */
function treeNode(snap: TreeSnapshot, node: TreeNodeData): HTMLElement {
  const block = document.createElement("div");
  block.className = "tree-node-block";

  const cell = document.createElement("div");
  cell.className = "cell tree-node";
  cell.dataset.id = node.id;
  cell.textContent = String(node.value);
  if (snap.activeId === node.id) cell.classList.add("active");
  const visit = snap.visited.find((v) => v.id === node.id);
  if (visit !== undefined) {
    cell.classList.add("visited");
    cell.dataset.visitedPosition = String(visit.position);
  }
  block.appendChild(cell);

  const children = document.createElement("div");
  children.className = "tree-children";
  appendTreeBranch(snap, node.leftId, "L", children);
  appendTreeBranch(snap, node.rightId, "R", children);
  block.appendChild(children);
  return block;
}

/** Одна ветка: метка L или R, вложенный узел или пустой маркер. */
function appendTreeBranch(
  snap: TreeSnapshot,
  childId: string,
  side: string,
  childrenEl: HTMLElement,
): void {
  const branch = document.createElement("div");
  branch.className = "tree-branch";
  branch.dataset.side = side;

  const label = document.createElement("div");
  label.className = "tree-branch-label";
  label.textContent = side;
  branch.appendChild(label);

  if (childId === "") {
    const empty = document.createElement("div");
    empty.className = "tree-node tree-empty";
    empty.textContent = "∅";
    branch.appendChild(empty);
  } else {
    const node = snap.nodes.find((n) => n.id === childId) as TreeNodeData;
    branch.appendChild(treeNode(snap, node));
  }
  childrenEl.appendChild(branch);
}

/**
 * Ветка kind="trie": рисует полную топологию Trie одним вложенным блоком
 * (кадр самодостаточен — перестраивается целиком на каждом кадре).
 * Корень-заглушка — ячейка "root", потомки — вложенные блоки по числу
 * rune-переходов (ветвление не ограничено двумя), ячейка несёт руну-метку
 * ребра; узлы-концы слов помечены маркером •. Активный путь шага — класс
 * active на каждой ячейке пути (только существующие узлы: при missing —
 * до родителя отсутствующего ребра, которого в топологии нет). Проверка
 * ребра (edgeCheck) и итог команды (result) рисуются чипами под шапкой
 * шага, когда они не null.
 */
function renderTrie(snap: TrieSnapshot, containerEl: HTMLElement): void {
  const wrap = document.createElement("div");
  wrap.className = "trie";

  const caption = document.createElement("div");
  caption.className = "operation";
  caption.textContent =
    snap.operation === "" ? "Исходное состояние" : `Шаг: ${snap.operation}`;
  wrap.appendChild(caption);

  if (snap.edgeCheck !== null) {
    const edge = document.createElement("div");
    edge.className = "trie-edge-check";
    edge.textContent = `Проверка ребра: «${snap.edgeCheck.rune}» — ${TRIE_EDGE_STATE_LABELS[snap.edgeCheck.state]}`;
    wrap.appendChild(edge);
  }
  if (snap.result !== null) {
    const result = document.createElement("div");
    result.className = "trie-result";
    // Пользователю — русская подпись итога; сырой enum закрытого множества
    // остаётся в data-result для тестов и программных клиентов.
    result.textContent = `Результат: ${TRIE_RESULT_LABELS[snap.result]}`;
    result.dataset.result = snap.result;
    wrap.appendChild(result);
  }

  const root = snap.nodes.find((n) => n.id === snap.rootId) as TrieNodeData;
  const onPath = new Set(snap.activePath);
  const byId = new Map(snap.nodes.map((n) => [n.id, n]));
  wrap.appendChild(trieNodeBlock(root, onPath, byId));

  containerEl.replaceChildren(wrap);
}

/** Человекочитаемая подпись состояния ребра edgeCheck. */
const TRIE_EDGE_STATE_LABELS: Record<TrieEdgeState, string> = {
  reused: "ребро уже есть — спускаемся",
  created: "новое ребро — узел создан",
  missing: "ребра нет — спуск невозможен",
};

/** Русская подпись итога команды по значениям закрытого множества result. */
const TRIE_RESULT_LABELS: Record<TrieResultValue, string> = {
  insert: "слово добавлено",
  "already-existed": "слово уже хранится",
  found: "слово найдено",
  "not-found": "слова нет — не найдено",
  "prefix-found": "префикс найден",
  "prefix-not-found": "префикса нет — не найдено",
  deleted: "слово удалено",
  "not-deleted": "слова нет — не удалено",
};

/**
 * Блок одного узла: ячейка с руной-меткой и вложенные ветки-потомки.
 * byId — карта идентификаторов снимка: спуск к потомкам без линейного
 * поиска по массиву узлов.
 */
function trieNodeBlock(
  node: TrieNodeData,
  onPath: Set<string>,
  byId: Map<string, TrieNodeData>,
): HTMLElement {
  const block = document.createElement("div");
  block.className = "trie-node-block";

  const cell = document.createElement("div");
  cell.className = "cell tree-node trie-node";
  cell.dataset.id = node.id;
  cell.textContent = `${trieRuneLabel(node.id)}${node.isEnd ? " •" : ""}`;
  if (onPath.has(node.id)) cell.classList.add("active");
  if (node.isEnd) cell.classList.add("trie-end");
  block.appendChild(cell);

  if (node.children.length > 0) {
    const children = document.createElement("div");
    children.className = "trie-children";
    for (const childId of node.children) {
      const child = byId.get(childId) as TrieNodeData;
      children.appendChild(trieNodeBlock(child, onPath, byId));
    }
    block.appendChild(children);
  }
  return block;
}

/** Руна-метка ребра из канонического идентификатора ("root" — у корня). */
function trieRuneLabel(id: string): string {
  const idx = id.lastIndexOf("/U+");
  if (idx < 0) return "root";
  // Код руны начинается после "U+" (idx — позиция "/", idx + 3 — первая
  // hex-цифра), без расчёта на побочные эффекты parseInt.
  return String.fromCodePoint(parseInt(id.slice(idx + 3), 16));
}

/**
 * Ветка kind="graph": снимок графа маршрута /api/run/graph (зеркало
 * render.GraphSnapshot). Топология — вершины 0..n-1 с детерминированной
 * круговой раскладкой (координаты на единичной окружности несёт сам кадр),
 * рёбра в направлении ввода, флаг directed; оба представления — список
 * и матрица смежности — обязаны присутствовать и согласовываться по
 * размеру с числом вершин. Преподаваемое состояние: активная вершина
 * (-1 — стартовый кадр), путь режима (рекурсии в dfs, кратчайший в bfs),
 * очередь и расстояния bfs, посещённые вершины с порядком и проверяемое
 * ребро (edgeCheck, состояние из закрытого множества).
 */

/** Внутренний помощник: бросает, если снимок не похож на снимок графа. */
function asGraphSnapshot(data: unknown): GraphSnapshot {
  if (data === null || typeof data !== "object") {
    throw new Error("снимок не объект");
  }
  const obj = data as Record<string, unknown>;
  if (typeof obj.mode !== "string" || obj.mode === "") {
    throw new Error("снимок графа: поле mode должно быть непустой строкой режима");
  }
  if (typeof obj.directed !== "boolean") {
    throw new Error("снимок графа: поле directed должно быть булевым");
  }
  if (!Array.isArray(obj.vertices)) {
    throw new Error("снимок графа: поле vertices должно быть массивом");
  }
  const ids = new Set<number>();
  for (const v of obj.vertices) {
    if (v === null || typeof v !== "object") {
      throw new Error("снимок графа: каждая вершина — объект {id, x, y}");
    }
    const vertex = v as Record<string, unknown>;
    if (typeof vertex.id !== "number" || !Number.isInteger(vertex.id) || (vertex.id as number) < 0) {
      throw new Error("снимок графа: поле id вершины должно быть неотрицательным целым");
    }
    if (ids.has(vertex.id as number)) {
      throw new Error("снимок графа: идентификаторы вершин должны быть уникальными");
    }
    ids.add(vertex.id as number);
    for (const field of ["x", "y"] as const) {
      if (typeof vertex[field] !== "number" || !Number.isFinite(vertex[field] as number)) {
        throw new Error(`снимок графа: поле ${field} вершины должно быть конечным числом`);
      }
    }
  }
  // Вершины — 0..n-1: по ним индексируются список смежности и матрица.
  if (obj.vertices.length > 0) {
    for (let i = 0; i < obj.vertices.length; i++) {
      if (!ids.has(i)) {
        throw new Error("снимок графа: вершины должны быть пронумерованы подряд 0..n-1");
      }
    }
  }
  if (
    typeof obj.start !== "number" ||
    !Number.isInteger(obj.start) ||
    // -1 — режим cycles: пользовательского старта у сканирования нет
    // (сканирование начинается с непосещённых корней), поэтому start = -1
    // и на непустом графе. В dfs/bfs старт обязан существовать.
    !(obj.start === -1 ? obj.mode === "cycles" : ids.has(obj.start as number))
  ) {
    throw new Error(
      "снимок графа: поле start должно быть идентификатором вершины (-1 только в режиме cycles)",
    );
  }
  if (!Array.isArray(obj.edges)) {
    throw new Error("снимок графа: поле edges должно быть массивом");
  }
  for (const e of obj.edges) {
    if (e === null || typeof e !== "object") {
      throw new Error("снимок графа: каждое ребро — объект {from, to}");
    }
    const edge = e as Record<string, unknown>;
    for (const field of ["from", "to"] as const) {
      if (typeof edge[field] !== "number" || !Number.isInteger(edge[field]) || !ids.has(edge[field] as number)) {
        throw new Error(`снимок графа: поле ${field} ребра должно быть идентификатором вершины`);
      }
    }
  }
  if (!Array.isArray(obj.adjacencyList) || obj.adjacencyList.length !== obj.vertices.length) {
    throw new Error(
      "снимок графа: поле adjacencyList должно быть массивом длины числа вершин — по списку на каждую вершину",
    );
  }
  for (const nbrs of obj.adjacencyList) {
    if (!Array.isArray(nbrs)) {
      throw new Error("снимок графа: список соседей вершины должен быть массивом");
    }
    let prev = -1;
    for (const nb of nbrs) {
      if (typeof nb !== "number" || !Number.isInteger(nb) || !ids.has(nb)) {
        throw new Error("снимок графа: сосед должен быть идентификатором вершины");
      }
      if ((nb as number) <= prev) {
        throw new Error("снимок графа: соседи в списке смежности должны идти по возрастанию номеров");
      }
      prev = nb as number;
    }
  }
  if (!Array.isArray(obj.matrix) || obj.matrix.length !== obj.vertices.length) {
    throw new Error(
      "снимок графа: поле matrix должно быть квадратной матрицей длины числа вершин",
    );
  }
  for (const row of obj.matrix) {
    if (!Array.isArray(row) || row.length !== obj.matrix.length) {
      throw new Error("снимок графа: матрица смежности должна быть квадратной");
    }
    for (const cell of row) {
      if (cell !== 0 && cell !== 1) {
        throw new Error("снимок графа: ячейка матрицы смежности должна быть 0 или 1");
      }
    }
  }
  if (typeof obj.active !== "number" || !Number.isInteger(obj.active)) {
    throw new Error("снимок графа: поле active должно быть целым числом (-1 — стартовый кадр)");
  }
  if ((obj.active as number) !== -1 && !ids.has(obj.active as number)) {
    throw new Error("снимок графа: поле active должно быть идентификатором вершины или -1");
  }
  if (!Array.isArray(obj.path)) {
    throw new Error("снимок графа: поле path должно быть массивом");
  }
  for (const v of obj.path) {
    if (typeof v !== "number" || !Number.isInteger(v) || !ids.has(v)) {
      throw new Error("снимок графа: путь режима состоит из идентификаторов вершин");
    }
  }
  // Состояние BFS: queue — уникальные вершины снимка, dist — по значению
  // на каждую вершину (-1 — не достигнута); вне bfs оба поля пусты.
  if (!Array.isArray(obj.queue)) {
    throw new Error("снимок графа: поле queue должно быть массивом");
  }
  const queueSeen = new Set<number>();
  for (const q of obj.queue) {
    if (typeof q !== "number" || !Number.isInteger(q) || !ids.has(q)) {
      throw new Error("снимок графа: очередь состоит из идентификаторов вершин");
    }
    if (queueSeen.has(q)) {
      throw new Error("снимок графа: вершина попадает в очередь не более одного раза");
    }
    queueSeen.add(q);
  }
  if (!Array.isArray(obj.dist)) {
    throw new Error("снимок графа: поле dist должно быть массивом");
  }
  if (obj.mode === "bfs") {
    if (obj.dist.length !== obj.vertices.length) {
      throw new Error("снимок графа: поле dist в режиме bfs должно быть длины числа вершин");
    }
    for (const d of obj.dist) {
      if (typeof d !== "number" || !Number.isInteger(d) || (d as number) < -1) {
        throw new Error("снимок графа: значения dist — целые не меньше -1 (-1 — не достигнута)");
      }
    }
  } else if (obj.queue.length !== 0 || obj.dist.length !== 0) {
    throw new Error("снимок графа: queue и dist вне режима bfs должны быть пусты");
  }
  if (
    typeof obj.target !== "number" ||
    !Number.isInteger(obj.target) ||
    !(obj.target === -1 || ids.has(obj.target as number))
  ) {
    throw new Error("снимок графа: поле target должно быть идентификатором вершины или -1 (цели нет)");
  }
  if (obj.mode !== "bfs" && obj.target !== -1) {
    throw new Error("снимок графа: target принимается только в режиме bfs");
  }
  if (!Array.isArray(obj.visited)) {
    throw new Error("снимок графа: поле visited должно быть массивом");
  }
  const seenVisits = new Set<number>();
  for (const v of obj.visited) {
    if (v === null || typeof v !== "object") {
      throw new Error("снимок графа: посещение должно быть объектом {vertex, position}");
    }
    const visit = v as Record<string, unknown>;
    if (typeof visit.vertex !== "number" || !Number.isInteger(visit.vertex) || !ids.has(visit.vertex)) {
      throw new Error("снимок графа: поле vertex посещения должно быть идентификатором вершины");
    }
    if (seenVisits.has(visit.vertex as number)) {
      throw new Error("снимок графа: вершина посещается не более одного раза");
    }
    seenVisits.add(visit.vertex as number);
    if (typeof visit.position !== "number" || !Number.isInteger(visit.position) || (visit.position as number) < 1) {
      throw new Error("снимок графа: поле position посещения должно быть положительным целым");
    }
  }
  // edgeCheck: null или объект {from, to, state} из закрытого множества.
  if (obj.edgeCheck !== null) {
    if (typeof obj.edgeCheck !== "object") {
      throw new Error("снимок графа: поле edgeCheck должно быть null или объектом {from, to, state}");
    }
    const check = obj.edgeCheck as Record<string, unknown>;
    for (const field of ["from", "to"] as const) {
      if (typeof check[field] !== "number" || !Number.isInteger(check[field]) || !ids.has(check[field] as number)) {
        throw new Error(`снимок графа: поле ${field} edgeCheck должно быть идентификатором вершины`);
      }
    }
    if (
      typeof check.state !== "string" ||
      !(GRAPH_EDGE_STATES as readonly string[]).includes(check.state)
    ) {
      // Значения допустимых состояний — из централизованного множества
      // (types.ts), чтобы сообщение не разошлось с валидацией.
      throw new Error(
        `снимок графа: поле edgeCheck.state — одно из ${GRAPH_EDGE_STATES.join(", ")}`,
      );
    }
  }
  // Раскраска вершин: в cycles — по цвету на каждую вершину снимка из
  // закрытого множества; вне cycles — обязательно пустой массив.
  // "unknown" — валидный диагностический sentinel (сервер помечает им цвет
  // вне white/gray/black): кадр принимается, чтобы ошибку было видно в
  // раскраске, а не спрятано под валидным цветом. Прочие строки отвергаются.
  if (!Array.isArray(obj.colors)) {
    throw new Error("снимок графа: поле colors должно быть массивом");
  }
  if (obj.mode === "cycles") {
    if (obj.colors.length !== obj.vertices.length) {
      throw new Error("снимок графа: поле colors в режиме cycles должно быть длины числа вершин");
    }
    for (const color of obj.colors) {
      if (typeof color !== "string" || !(GRAPH_VERTEX_COLORS as readonly string[]).includes(color)) {
        throw new Error(
          `снимок графа: цвет вершины — одно из ${GRAPH_VERTEX_COLORS.join(", ")}`,
        );
      }
    }
  } else if (obj.colors.length !== 0) {
    throw new Error("снимок графа: поле colors вне режима cycles должно быть пустым");
  }
  // Свидетель цикла: null или ребро {from, to} между существующими
  // вершинами; только в режиме cycles.
  if (obj.witness !== null) {
    if (typeof obj.witness !== "object") {
      throw new Error("снимок графа: поле witness должно быть null или ребром {from, to}");
    }
    const witness = obj.witness as Record<string, unknown>;
    for (const field of ["from", "to"] as const) {
      if (
        typeof witness[field] !== "number" ||
        !Number.isInteger(witness[field]) ||
        !ids.has(witness[field] as number)
      ) {
        throw new Error(`снимок графа: поле ${field} witness должно быть идентификатором вершины`);
      }
    }
    if (obj.mode !== "cycles") {
      throw new Error("снимок графа: witness принимается только в режиме cycles");
    }
  }
  if (typeof obj.operation !== "string") {
    throw new Error("снимок графа: поле operation должно быть строкой");
  }
  if (typeof obj.result !== "string") {
    throw new Error(
      "снимок графа: поле result должно быть строкой (пустой — у шага нет итога)",
    );
  }
  return obj as unknown as GraphSnapshot;
}

/** Является ли кадр снимком графа с допустимыми полями. */
export function isGraphFrame(frame: Frame): boolean {
  if (frame.kind !== KIND_GRAPH) return false;
  try {
    asGraphSnapshot(frame.data);
    return true;
  } catch {
    return false;
  }
}

/**
 * Ветка kind="graph": рисует полную топологию на круговой раскладке —
 * SVG-рёбра между позициями вершин (общие координаты в полях раскладки
 * внутри viewBox 0..100, ячейки вершин поверх; петля — явная дуга снаружи
 * вершины; у directed ребро обрезается у ячейки цели, чтобы стрелка не
 * пряталась под ней), ячейки вершин поверх; активная вершина — класс
 * active, вершины пути режима — on-path, посещённые — visited с номером
 * позиции. Проверяемое ребро подсвечивается состоянием из edgeCheck.
 * В bfs рядом с холстом — очередь и расстояния, в финале — кратчайший путь.
 * Рядом — оба представления: список и матрица смежности. Кадр
 * самодостаточен — рисуется заново целиком на каждом кадре.
 */
function renderGraph(snap: GraphSnapshot, containerEl: HTMLElement): void {
  const wrap = document.createElement("div");
  wrap.className = "graph";

  const caption = document.createElement("div");
  caption.className = "operation";
  caption.textContent =
    snap.operation === "" ? "Исходное состояние" : `Шаг: ${snap.operation}`;
  wrap.appendChild(caption);

  const mode = document.createElement("div");
  mode.className = "graph-mode";
  // Старт показывается, только если он существует: в кадре cycles на пустом
  // графе снимок несёт start = -1 (стартовой вершины нет — сканировать
  // нечего), и «старт: -1» вводил бы в заблуждение. Цель — только bfs.
  const startNote = snap.start >= 0 ? ` · старт: ${snap.start}` : "";
  const targetNote = snap.mode === "bfs" && snap.target >= 0 ? ` · цель: ${snap.target}` : "";
  mode.textContent = `Режим: ${snap.mode} · граф ${snap.directed ? "ориентированный" : "неориентированный"}${startNote}${targetNote}`;
  wrap.appendChild(mode);

  // Итог Run (bfs: путь/«пути нет»; cycles: «циклов нет»): строка результата,
  // когда шаг её несёт; сырой итог остаётся в data-result для тестов и клиентов.
  if (snap.result !== "") {
    const result = document.createElement("div");
    result.className = "graph-result";
    result.textContent = `Результат: ${snap.result}`;
    result.dataset.result = snap.result;
    wrap.appendChild(result);
  }

  // Найденное цикличное ребро: та же ориентация from→to, что у проверки
  // (и у поля edgeCheck финального кадра).
  if (snap.witness !== null) {
    const witness = document.createElement("div");
    witness.className = "graph-witness";
    witness.textContent = `Цикличное ребро: ${snap.witness.from}→${snap.witness.to}`;
    witness.dataset.from = String(snap.witness.from);
    witness.dataset.to = String(snap.witness.to);
    wrap.appendChild(witness);
  }

  // Раскраска вершин режима cycles: ячейки несут data-color, здесь — легенда.
  if (snap.mode === "cycles") {
    const legend = document.createElement("div");
    legend.className = "graph-color-legend";
    legend.textContent = snap.directed
      ? "Цвета: белый — не посещена, серый — на пути рекурсии, чёрный — завершена."
      : "Цвета: белая — не посещена, чёрная — посещена.";
    wrap.appendChild(legend);
    // Диагностический sentinel: нормальный алгоритм его не выдаёт, поэтому
    // отдельная заметная строка, а не ещё один пункт обычной легенды.
    if (snap.colors.includes("unknown")) {
      const unknownNote = document.createElement("div");
      unknownNote.className = "graph-color-unknown";
      unknownNote.textContent =
        "Неизвестный цвет вершины — диагностическая ошибка данных.";
      wrap.appendChild(unknownNote);
    }
  }

  // Восстановленный кратчайший путь bfs: вершины уже подсвечены on-path
  // на холсте, строка называет путь явно.
  if (snap.mode === "bfs" && snap.path.length > 0) {
    const path = document.createElement("div");
    path.className = "graph-path";
    path.textContent = `Кратчайший путь: ${snap.path.join(" → ")}`;
    wrap.appendChild(path);
  }

  if (snap.edgeCheck !== null) {
    const edge = document.createElement("div");
    edge.className = "graph-edge-check";
    edge.textContent = `Проверка ребра: ${snap.edgeCheck.from}→${snap.edgeCheck.to} — ${graphEdgeStateLabel(snap.mode, snap.directed, snap.edgeCheck.state)}`;
    wrap.appendChild(edge);
  }

  // Состояние BFS: очередь FIFO и расстояния от старта по вершинам.
  if (snap.mode === "bfs") {
    const queue = document.createElement("div");
    queue.className = "graph-queue";
    queue.textContent = snap.queue.length > 0 ? `Очередь: ${snap.queue.join(" → ")}` : "Очередь: пуста";
    wrap.appendChild(queue);

    const dist = document.createElement("div");
    dist.className = "graph-dist";
    const distLabel = document.createElement("span");
    distLabel.textContent = "Расстояния:";
    dist.appendChild(distLabel);
    snap.dist.forEach((d, v) => {
      const item = document.createElement("span");
      item.className = "graph-dist-item";
      item.dataset.vertex = String(v);
      item.dataset.dist = String(d);
      item.textContent = `${v}: ${d}`;
      dist.appendChild(item);
    });
    wrap.appendChild(dist);
  }

  wrap.appendChild(graphCanvas(snap));

  const representations = document.createElement("div");
  representations.className = "graph-representations";
  representations.appendChild(graphAdjacencyList(snap));
  representations.appendChild(graphMatrix(snap));
  wrap.appendChild(representations);

  containerEl.replaceChildren(wrap);
}

/** Человекочитаемая подпись состояния проверки ребра по режиму обхода. */
function graphEdgeStateLabel(
  mode: string,
  directed: boolean,
  state: GraphEdgeCheck["state"],
): string {
  if (state === "cycle") {
    return directed
      ? "обратное ребро в серую вершину — цикл"
      : "вершина посещена и не родитель — цикл";
  }
  if (state === "parent") return "родитель — не цикл";
  if (state === "skip") return "вершина уже посещена — пропускаем";
  return mode === "bfs" ? "вершина не посещена — ставим в очередь" : "вершина не посещена — углубляемся";
}

/**
 * Холст графа: SVG-рёбра и ячейки вершин на круговой раскладке.
 * Рёбра и вершины живут в одной системе координат: вершина (x, y)
 * единичной окружности попадает в одну и ту же точку graphPt и в SVG
 * (viewBox 0..100), и в ячейке-вершине (проценты того же холста) —
 * координаты рёбер совпадают с центрами ячеек. Холст квадратный
 * (aspect-ratio в CSS), поэтому масштаб SVG равномерный; толщина обводки
 * держится в экранных пикселях через non-scaling-stroke (viewBox
 * масштабируется на холст — без этого обводка растягивается вместе с ним).
 */
const GRAPH_SVG_NS = "http://www.w3.org/2000/svg";

/**
 * Поля круговой раскладки в единицах viewBox: единичная окружность
 * вписывается в квадрат 16..84, а не в границу холста 0..100. Наружу от
 * вершины петля выходит на offset+radius (15 единиц), ячейка — на свою
 * полудиагональ (≈4.5): поля 16 оставляют петле запас в 1 единицу до края
 * viewBox и не дают ячейкам вершин обрезаться краем холста на карточных
 * вершинах (вершина 0 — точно наверху окружности, раньше петля на ней была
 * целиком за пределами viewBox).
 */
const GRAPH_LAYOUT_MARGIN = 16;

/**
 * Полусторона ячейки вершины в единицах viewBox: ячейка — квадрат 6.4%
 * холста со скруглёнными углами (style.css .graph-node), а единицы viewBox
 * растягиваются на квадратный холст — полусторона постоянна при любой
 * ширине. Квадрат, а не круг: граница ячейки вдоль направления ребра
 * зависит от угла (по диагонали — до полудиагонали half·√2), поэтому
 * обрезка directed-рёбер считается покоординатно от полустороны, а не по
 * радиусу окружности. Размер подобран под плотный граф на максимуме
 * (20 вершин): хорда соседних вершин ≈10.6 единицы, и даже с учётом
 * подсветки active (×1.1) ячейки не перекрываются — между ними остаётся
 * зазор ≈0.8–1.6 единицы, рёбра не тонут целиком.
 */
const GRAPH_NODE_HALF_SIDE = 3.2;

/**
 * Коэффициент подсветки активной вершины: renderer пишет его в inline
 * transform ячейки (graphNodeScale — активная 1.1 старше посещённой
 * 1.05). Ячейка активной вершины крупнее: обрезка directed-ребра у её
 * границы учитывает масштаб, иначе остриё прячется под разросшейся
 * ячейкой.
 */
const GRAPH_NODE_ACTIVE_SCALE = 1.1;

/**
 * Коэффициент подсветки посещённой вершины: renderer пишет его в inline
 * transform ячейки (graphNodeScale). Посещённая вершина крупнее базовой
 * ячейки: обрезка directed-ребра у её границы учитывает масштаб, иначе
 * остриё прячется под разросшейся ячейкой. Масштаб активной вершины (1.1)
 * старше посещённого (1.05).
 */
const GRAPH_NODE_VISITED_SCALE = 1.05;

/**
 * Масштаб ячейки вершины по состоянию кадра: активная — 1.1 (старше
 * посещённой), посещённая — 1.05, прочие — 1. Один источник масштаба для
 * двух потребителей: inline transform ячейки (часть публичного DOM-вывода
 * renderer — inline сильнее любого правила style.css, в том числе generic
 * .cell.visited со своим scale(1.05), поэтому центр ячейки не зависит от
 * каскада) и обрезки directed-рёбер у границы ячейки цели.
 */
function graphNodeScale(snap: GraphSnapshot, id: number): number {
  if (snap.active === id) return GRAPH_NODE_ACTIVE_SCALE;
  if (snap.visited.some((item) => item.vertex === id)) return GRAPH_NODE_VISITED_SCALE;
  return 1;
}

/** Единичная окружность снимка → общие координаты SVG/ячеек (в полях 16..84). */
function graphPt(v: GraphVertexLike): [number, number] {
  return [
    GRAPH_LAYOUT_MARGIN + (v.x + 1) * (50 - GRAPH_LAYOUT_MARGIN),
    GRAPH_LAYOUT_MARGIN + (v.y + 1) * (50 - GRAPH_LAYOUT_MARGIN),
  ];
}

/** Позиции вершин и рёбер снимка для построения холста. */
interface GraphVertexLike {
  x: number;
  y: number;
}

/**
 * Петля (self-loop): явная дуга-«пузырь» снаружи вершины — линия от
 * вершины к себе нулевой длины и невидима. Центр петли смещён от центра
 * холста наружу (вершина на единичной окружности — направление наружу
 * это (x, y)), края дуги смотрят в сторону вершины, разрыв между ними —
 * «крепление» петли к вершине.
 */
function graphSelfLoopPath(v: GraphVertexLike): string {
  const [px, py] = graphPt(v);
  const radius = 5;
  const offset = 10; // полусторона ячейки вершины (~3.2) + запас
  const cx = px + v.x * offset;
  const cy = py + v.y * offset;
  // Направление от центра петли к вершине; края дуги — по обе стороны
  // от него, длинная часть дуги уходит наружу.
  const inward = Math.atan2(-v.y, -v.x);
  const gap = 1.9;
  const sx = cx + radius * Math.cos(inward + gap);
  const sy = cy + radius * Math.sin(inward + gap);
  const ex = cx + radius * Math.cos(inward - gap);
  const ey = cy + radius * Math.sin(inward - gap);
  // Малая дуга (large-arc=0) при sweep=1 — пузырь вокруг (cx, cy): он
  // выступает наружу ровно на offset+radius от вершины и остаётся в полях
  // раскладки. Флаг large-arc=1 выбирал бы центр по другую сторону хорды —
  // дуга раздувалась бы глубже полей и обрезалась краем viewBox.
  return `M ${sx} ${sy} A ${radius} ${radius} 0 0 1 ${ex} ${ey}`;
}

/** Холст графа: SVG-рёбра и ячейки вершин на круговой раскладке. */
function graphCanvas(snap: GraphSnapshot): HTMLElement {
  const canvas = document.createElement("div");
  canvas.className = "graph-canvas";

  const byId = new Map(snap.vertices.map((v) => [v.id, v]));
  const svg = document.createElementNS(GRAPH_SVG_NS, "svg");
  svg.setAttribute("viewBox", "0 0 100 100");
  svg.setAttribute("class", "graph-edges");
  if (snap.directed) {
    // Стрелка направленного ребра: один маркер в defs на весь кадр.
    // Размер — в пользовательских единицах (userSpaceOnUse): единицы
    // viewBox растянуты на холст, экранный размер стрелки не зависит
    // от толщины обводки и не растягивается вместе с ней. refX=10 —
    // в конце линии стоит остриё (x=10 в marker viewBox): линия
    // обрезается у границы ячейки цели, и стрелка лежит на линии
    // снаружи непрозрачной ячейки, а не прячется под ней.
    const defs = document.createElementNS(GRAPH_SVG_NS, "defs");
    const marker = document.createElementNS(GRAPH_SVG_NS, "marker");
    marker.setAttribute("id", "graph-arrow");
    marker.setAttribute("viewBox", "0 0 10 10");
    marker.setAttribute("refX", "10");
    marker.setAttribute("refY", "5");
    marker.setAttribute("markerUnits", "userSpaceOnUse");
    marker.setAttribute("markerWidth", "4");
    marker.setAttribute("markerHeight", "4");
    marker.setAttribute("orient", "auto-start-reverse");
    const path = document.createElementNS(GRAPH_SVG_NS, "path");
    path.setAttribute("d", "M 0 0 L 10 5 L 0 10 z");
    marker.appendChild(path);
    defs.appendChild(marker);
    svg.appendChild(defs);
  }
  for (const e of snap.edges) {
    const from = byId.get(e.from) as GraphSnapshot["vertices"][number];
    const to = byId.get(e.to) as GraphSnapshot["vertices"][number];
    // Петля — явная дуга; обычное ребро — линия между центрами ячеек.
    let shape: SVGElement;
    if (e.from === e.to) {
      shape = document.createElementNS(GRAPH_SVG_NS, "path");
      shape.setAttribute("d", graphSelfLoopPath(from));
    } else {
      const line = document.createElementNS(GRAPH_SVG_NS, "line");
      const [x1, y1] = graphPt(from);
      const [tx, ty] = graphPt(to);
      let x2 = tx;
      let y2 = ty;
      if (snap.directed) {
        // Остриё marker-end стоит в конце линии: без обрезки линия шла бы
        // center-to-center и стрелка целиком пряталась бы под непрозрачной
        // ячейкой вершины. Directed-ребро заканчивается у границы ячейки
        // цели — стрелка снаружи, остриё касается края. Undirected-линия
        // идёт center-to-center: её концы под ячейками и есть присоединение
        // ребра к вершине.
        //
        // Ячейка — скруглённый КВАДРАТ, а не круг: расстояние от её центра
        // до границы вдоль направления ребра — полусторона, делённая на
        // максимум координат единичного направления (по диагонали граница
        // дальше — до полудиагонали). Постоянная радиальная обрезка на
        // диагональных рёбах оставляла остриё внутри квадрата. Активная
        // вершина рисуется с масштабом 1.1, посещённая — с 1.05: их ячейки
        // разрастаются, обрезка учитывает масштаб.
        const dx = tx - x1;
        const dy = ty - y1;
        const len = Math.hypot(dx, dy);
        if (len > 0) {
          const ux = dx / len;
          const uy = dy / len;
          // Полусторона — по масштабу состояния цели (graphNodeScale:
          // активная 1.1 старше посещённой 1.05) — от той же ячейки,
          // которую renderer рисует в inline transform.
          const half = GRAPH_NODE_HALF_SIDE * graphNodeScale(snap, e.to);
          const trim = Math.min(half / Math.max(Math.abs(ux), Math.abs(uy)), len / 2);
          x2 = tx - ux * trim;
          y2 = ty - uy * trim;
        }
      }
      line.setAttribute("x1", String(x1));
      line.setAttribute("y1", String(y1));
      line.setAttribute("x2", String(x2));
      line.setAttribute("y2", String(y2));
      shape = line;
    }
    shape.setAttribute("class", "graph-edge");
    // Экранная толщина обводки: stroke-width в CSS — экранные пиксели,
    // масштаб viewBox на толщину не влияет.
    shape.setAttribute("vector-effect", "non-scaling-stroke");
    shape.dataset.edge = `${e.from}-${e.to}`;
    if (
      snap.edgeCheck !== null &&
      // Undirected-ребро ввода — то же ребро, что и обратная запись списка
      // смежности: подсвечиваем по паре вершин без учёта направления.
      ((snap.edgeCheck.from === e.from && snap.edgeCheck.to === e.to) ||
        (!snap.directed && snap.edgeCheck.from === e.to && snap.edgeCheck.to === e.from))
    ) {
      shape.classList.add("active");
      shape.dataset.state = snap.edgeCheck.state;
    }
    // Найденный свидетель цикла — то же ребро в ориентации проверки;
    // подсвечивается отдельным классом в финальном кадре.
    if (
      snap.witness !== null &&
      ((snap.witness.from === e.from && snap.witness.to === e.to) ||
        (!snap.directed && snap.witness.from === e.to && snap.witness.to === e.from))
    ) {
      shape.classList.add("witness");
      shape.dataset.witness = "true";
    }
    if (snap.directed) {
      shape.setAttribute("marker-end", "url(#graph-arrow)");
    }
    svg.appendChild(shape);
  }
  canvas.appendChild(svg);

  const onPath = new Set(snap.path);
  for (const v of snap.vertices) {
    const cell = document.createElement("div");
    cell.className = "cell graph-node";
    cell.dataset.id = String(v.id);
    cell.textContent = String(v.id);
    // Раскраска вершин режима cycles: класс и data-color на каждой ячейке.
    const color = snap.colors[v.id];
    if (color !== undefined) {
      cell.dataset.color = color;
      cell.classList.add(`color-${color}`);
    }
    // Единичная окружность кадра → проценты холста: тот же transform,
    // что у координат рёбер — ячейка стоит ровно на конце своего ребра.
    const [left, top] = graphPt(v);
    cell.style.left = `${left}%`;
    cell.style.top = `${top}%`;
    // Центрирование и масштаб состояния — inline transform, часть
    // публичного DOM-вывода renderer (graphNodeScale: активная 1.1
    // старше посещённой 1.05, прочие ×1): inline сильнее любого правила
    // style.css — центр ячейки не зависит от каскада.
    cell.style.transform = `translate(-50%, -50%) scale(${graphNodeScale(snap, v.id)})`;
    if (snap.active === v.id) cell.classList.add("active");
    if (onPath.has(v.id)) cell.classList.add("on-path");
    const visit = snap.visited.find((item) => item.vertex === v.id);
    if (visit !== undefined) {
      cell.classList.add("visited");
      cell.dataset.visitedPosition = String(visit.position);
    }
    // Расстояние BFS — на самой ячейке (в bfs dist согласован с вершинами).
    if (snap.mode === "bfs") {
      cell.dataset.dist = String(snap.dist[v.id]);
    }
    canvas.appendChild(cell);
  }
  return canvas;
}

/** Список смежности: по строке на вершину, соседи по возрастанию. */
function graphAdjacencyList(snap: GraphSnapshot): HTMLElement {
  const block = document.createElement("div");
  block.className = "graph-adjacency";

  const label = document.createElement("div");
  label.className = "graph-representation-label";
  label.textContent = "Список смежности:";
  block.appendChild(label);

  snap.adjacencyList.forEach((nbrs, v) => {
    const row = document.createElement("div");
    row.className = "graph-adj-row";
    row.dataset.vertex = String(v);
    const vertex = document.createElement("span");
    vertex.className = "graph-adj-vertex";
    vertex.textContent = `${v}:`;
    row.appendChild(vertex);
    for (const u of nbrs) {
      const nb = document.createElement("span");
      nb.className = "graph-adj-neighbor";
      nb.dataset.vertex = String(u);
      nb.textContent = String(u);
      row.appendChild(nb);
    }
    block.appendChild(row);
  });
  return block;
}

/** Матрица смежности: V×V ячеек из нулей и единиц. */
function graphMatrix(snap: GraphSnapshot): HTMLElement {
  const block = document.createElement("div");
  block.className = "graph-matrix";

  const label = document.createElement("div");
  label.className = "graph-representation-label";
  label.textContent = "Матрица смежности:";
  block.appendChild(label);

  snap.matrix.forEach((row, u) => {
    const rowEl = document.createElement("div");
    rowEl.className = "graph-matrix-row";
    rowEl.dataset.vertex = String(u);
    for (const cell of row) {
      const cellEl = document.createElement("span");
      cellEl.className = "graph-matrix-cell";
      cellEl.textContent = String(cell);
      rowEl.appendChild(cellEl);
    }
    block.appendChild(rowEl);
  });
  return block;
}

/**
 * Ветка kind="heap": снимок min-кучи маршрута /api/run/heap (зеркало
 * render.HeapSnapshot). Массив и полное бинарное дерево несут одни и те же
 * пары с индексами; состояние шага — активный индекс, фаза, сравниваемая
 * пара, фактический обмен и извлечённый минимум. Пустая куча рисуется явным
 * маркером.
 */

/** Проверка целого поля снимка кучи. */
function heapInt(value: unknown, field: string): number {
  if (typeof value !== "number" || !Number.isInteger(value)) {
    throw new Error(`снимок кучи: поле ${field} должно быть целым числом`);
  }
  return value;
}

/** Проверка пары (priority, value) в снимке кучи. */
function asHeapPair(value: unknown, field: string): HeapPair {
  if (value === null || typeof value !== "object") {
    throw new Error(`снимок кучи: поле ${field} должно быть объектом {priority, value}`);
  }
  const pair = value as Record<string, unknown>;
  const priority = heapInt(pair.priority, `${field}.priority`);
  const itemValue = heapInt(pair.value, `${field}.value`);
  return { priority, value: itemValue };
}

/** Равны ли две пары по значениям (индекс массива в пару не входит). */
function sameHeapPair(pair: HeapPair, item: HeapPair): boolean {
  return pair.priority === item.priority && pair.value === item.value;
}

/** Внутренний помощник: бросает, если снимок не похож на снимок кучи. */
function asHeapSnapshot(data: unknown): HeapSnapshot {
  if (data === null || typeof data !== "object") {
    throw new Error("снимок не объект");
  }
  const obj = data as Record<string, unknown>;

  if (!Array.isArray(obj.items)) {
    throw new Error("снимок кучи: поле items должно быть массивом");
  }
  const items: HeapPair[] = [];
  obj.items.forEach((value, i) => {
    if (value === null || typeof value !== "object") {
      throw new Error("снимок кучи: элемент массива — объект {index, priority, value}");
    }
    const item = value as Record<string, unknown>;
    if (heapInt(item.index, `items[${i}].index`) !== i) {
      throw new Error("снимок кучи: индексы элементов массива должны идти по порядку 0..n-1");
    }
    items.push(asHeapPair(item, `items[${i}]`));
  });

  if (!Array.isArray(obj.tree)) {
    throw new Error("снимок кучи: поле tree должно быть массивом");
  }
  if (obj.tree.length !== items.length) {
    throw new Error(
      "снимок кучи: дерево должно содержать по узлу на каждый элемент массива",
    );
  }
  obj.tree.forEach((value, i) => {
    if (value === null || typeof value !== "object") {
      throw new Error(
        "снимок кучи: узел дерева — объект {index, priority, value, parent, left, right, depth}",
      );
    }
    const node = value as Record<string, unknown>;
    if (heapInt(node.index, `tree[${i}].index`) !== i) {
      throw new Error("снимок кучи: индексы узлов дерева должны идти по порядку 0..n-1");
    }
    if (!sameHeapPair(asHeapPair(node, `tree[${i}]`), items[i])) {
      throw new Error(`снимок кучи: узел дерева ${i} не совпадает с элементом массива`);
    }
    const parent = i > 0 ? Math.floor((i - 1) / 2) : -1;
    if (heapInt(node.parent, `tree[${i}].parent`) !== parent) {
      throw new Error(`снимок кучи: родитель узла ${i} не соответствует индексу`);
    }
    const left = 2 * i + 1 < items.length ? 2 * i + 1 : -1;
    const right = 2 * i + 2 < items.length ? 2 * i + 2 : -1;
    if (heapInt(node.left, `tree[${i}].left`) !== left) {
      throw new Error(`снимок кучи: левый потомок узла ${i} не соответствует индексу`);
    }
    if (heapInt(node.right, `tree[${i}].right`) !== right) {
      throw new Error(`снимок кучи: правый потомок узла ${i} не соответствует индексу`);
    }
    let depth = 0;
    for (let p = i; p > 0; p = Math.floor((p - 1) / 2)) depth++;
    if (heapInt(node.depth, `tree[${i}].depth`) !== depth) {
      throw new Error(`снимок кучи: глубина узла ${i} не соответствует индексу`);
    }
  });

  const active = heapInt(obj.active, "active");
  if (active !== -1 && (active < 0 || active >= items.length)) {
    throw new Error("снимок кучи: active должен быть -1 или индексом элемента массива");
  }
  if (typeof obj.phase !== "string" || !(HEAP_PHASES as readonly string[]).includes(obj.phase)) {
    throw new Error(`снимок кучи: phase — одно из ${HEAP_PHASES.join(", ")}`);
  }
  if (typeof obj.operation !== "string") {
    throw new Error("снимок кучи: поле operation должно быть строкой");
  }

  let compare: HeapCompareData | null = null;
  if (obj.compare !== null) {
    if (obj.compare === undefined || typeof obj.compare !== "object") {
      throw new Error("снимок кучи: compare должен быть null или объектом {a, b, itemA, itemB, less}");
    }
    const raw = obj.compare as Record<string, unknown>;
    const a = heapInt(raw.a, "compare.a");
    const b = heapInt(raw.b, "compare.b");
    if (a < 0 || a >= items.length || b < 0 || b >= items.length) {
      throw new Error("снимок кучи: индексы compare должны указывать в массив");
    }
    const itemA = asHeapPair(raw.itemA, "compare.itemA");
    const itemB = asHeapPair(raw.itemB, "compare.itemB");
    if (!sameHeapPair(itemA, items[a]) || !sameHeapPair(itemB, items[b])) {
      throw new Error("снимок кучи: значения compare не совпадают с элементами массива");
    }
    if (typeof raw.less !== "boolean") {
      throw new Error("снимок кучи: поле compare.less должно быть булевым");
    }
    compare = { a, b, itemA, itemB, less: raw.less };
  }

  let swap: HeapSwapData | null = null;
  if (obj.swap !== null) {
    if (obj.swap === undefined || typeof obj.swap !== "object") {
      throw new Error("снимок кучи: swap должен быть null или объектом {a, b, itemA, itemB}");
    }
    const raw = obj.swap as Record<string, unknown>;
    const a = heapInt(raw.a, "swap.a");
    const b = heapInt(raw.b, "swap.b");
    if (a < 0 || a >= items.length || b < 0 || b >= items.length) {
      throw new Error("снимок кучи: индексы swap должны указывать в массив");
    }
    const itemA = asHeapPair(raw.itemA, "swap.itemA");
    const itemB = asHeapPair(raw.itemB, "swap.itemB");
    // Снимок обмена — состояние после обмена: значения переехали местами.
    if (!sameHeapPair(itemA, items[b]) || !sameHeapPair(itemB, items[a])) {
      throw new Error("снимок кучи: значения swap не совпадают с обменянными элементами массива");
    }
    swap = { a, b, itemA, itemB };
  }
  if (compare !== null && swap !== null) {
    throw new Error("снимок кучи: шаг не может быть одновременно сравнением и обменом");
  }

  let extracted: HeapPair | null = null;
  if (obj.extracted !== null) {
    if (obj.extracted === undefined) {
      throw new Error("снимок кучи: поле extracted обязательно (null — шаг без извлечения)");
    }
    extracted = asHeapPair(obj.extracted, "extracted");
  }

  return { ...obj, compare, swap, extracted } as unknown as HeapSnapshot;
}

/** Является ли кадр снимком min-кучи с допустимыми полями. */
export function isHeapFrame(frame: Frame): boolean {
  if (frame.kind !== KIND_HEAP) return false;
  try {
    asHeapSnapshot(frame.data);
    return true;
  } catch {
    return false;
  }
}

/** Русские подписи фаз операции min-кучи. */
const HEAP_PHASE_LABELS: Record<string, string> = {
  push: "вставка",
  "sift-up": "просеивание вверх (sift up)",
  "sift-down": "просеивание вниз (sift down)",
  pop: "извлечение минимума",
};

/** Пара для подписи: «priority: value». */
function heapPairLabel(pair: HeapPair): string {
  return `${pair.priority}: ${pair.value}`;
}

/**
 * Ветка kind="heap": рисует массив и соответствующее полное бинарное дерево
 * (кадр самодостаточен — перерисовывается целиком). Подсветки: active —
 * активный индекс шага, compare — сравниваемая пара, swap — обменянная
 * пара. Извлечённый минимум и фаза операции — отдельными строками.
 */
function renderHeap(snap: HeapSnapshot, containerEl: HTMLElement): void {
  const wrap = document.createElement("div");
  wrap.className = "heap";

  const caption = document.createElement("div");
  caption.className = "operation";
  caption.textContent =
    snap.operation === "" ? "Исходное состояние" : `Шаг: ${snap.operation}`;
  wrap.appendChild(caption);

  if (snap.phase !== "") {
    const phase = document.createElement("div");
    phase.className = "heap-phase";
    phase.textContent = `Фаза: ${HEAP_PHASE_LABELS[snap.phase]}`;
    phase.dataset.phase = snap.phase;
    wrap.appendChild(phase);
  }
  if (snap.extracted !== null) {
    const extracted = document.createElement("div");
    extracted.className = "heap-extracted";
    extracted.textContent = `Извлечён минимум: ${heapPairLabel(snap.extracted)}`;
    extracted.dataset.priority = String(snap.extracted.priority);
    extracted.dataset.value = String(snap.extracted.value);
    wrap.appendChild(extracted);
  }
  if (snap.compare !== null) {
    const compare = document.createElement("div");
    compare.className = "heap-compare";
    compare.textContent = `Сравнение индексов ${snap.compare.a} и ${snap.compare.b}: ${heapPairLabel(
      snap.compare.itemA,
    )} ${snap.compare.less ? "меньше" : "не меньше"} ${heapPairLabel(snap.compare.itemB)}`;
    compare.dataset.a = String(snap.compare.a);
    compare.dataset.b = String(snap.compare.b);
    compare.dataset.less = String(snap.compare.less);
    wrap.appendChild(compare);
  }
  if (snap.swap !== null) {
    const swap = document.createElement("div");
    swap.className = "heap-swap";
    swap.textContent = `Обмен индексов ${snap.swap.a} и ${snap.swap.b}: ${heapPairLabel(
      snap.swap.itemA,
    )} ↔ ${heapPairLabel(snap.swap.itemB)}`;
    swap.dataset.a = String(snap.swap.a);
    swap.dataset.b = String(snap.swap.b);
    wrap.appendChild(swap);
  }

  const compareSet = new Set(snap.compare === null ? [] : [snap.compare.a, snap.compare.b]);
  const swapSet = new Set(snap.swap === null ? [] : [snap.swap.a, snap.swap.b]);

  const treeLabel = document.createElement("div");
  treeLabel.className = "heap-label";
  treeLabel.textContent = "Полное бинарное дерево:";
  wrap.appendChild(treeLabel);

  if (snap.items.length === 0) {
    const empty = document.createElement("div");
    empty.className = "heap-empty";
    empty.textContent = "Куча пустая";
    wrap.appendChild(empty);
  } else {
    const tree = document.createElement("div");
    tree.className = "heap-tree";
    tree.appendChild(heapTreeNode(snap, 0, compareSet, swapSet));
    wrap.appendChild(tree);
  }

  const arrayLabel = document.createElement("div");
  arrayLabel.className = "heap-label";
  arrayLabel.textContent = "Внутренний массив (индекс → priority: value):";
  wrap.appendChild(arrayLabel);

  const array = document.createElement("div");
  array.className = "heap-array";
  snap.items.forEach((item) => {
    const cell = document.createElement("div");
    cell.className = "cell heap-cell";
    cell.dataset.index = String(item.index);
    cell.dataset.priority = String(item.priority);
    cell.dataset.value = String(item.value);
    const indexLabel = document.createElement("span");
    indexLabel.className = "heap-index";
    indexLabel.textContent = `#${item.index}`;
    const pairLabel = document.createElement("span");
    pairLabel.className = "heap-pair";
    pairLabel.textContent = heapPairLabel(item);
    cell.appendChild(indexLabel);
    cell.appendChild(pairLabel);
    if (snap.active === item.index) cell.classList.add("active");
    if (compareSet.has(item.index)) cell.classList.add("compare");
    if (swapSet.has(item.index)) cell.classList.add("swap");
    array.appendChild(cell);
  });
  wrap.appendChild(array);

  containerEl.replaceChildren(wrap);
}

/** Узел полного бинарного дерева кучи с ветками L/R по индексам массива. */
function heapTreeNode(
  snap: HeapSnapshot,
  index: number,
  compareSet: Set<number>,
  swapSet: Set<number>,
): HTMLElement {
  const node = snap.tree[index] as HeapNodeData;
  const block = document.createElement("div");
  block.className = "heap-tree-node-block";

  const cell = document.createElement("div");
  cell.className = "cell heap-tree-node";
  cell.dataset.index = String(node.index);
  cell.dataset.priority = String(node.priority);
  cell.dataset.value = String(node.value);
  const indexLabel = document.createElement("span");
  indexLabel.className = "heap-index";
  indexLabel.textContent = `#${node.index}`;
  const pairLabel = document.createElement("span");
  pairLabel.className = "heap-pair";
  pairLabel.textContent = heapPairLabel(node);
  cell.appendChild(indexLabel);
  cell.appendChild(pairLabel);
  if (snap.active === node.index) cell.classList.add("active");
  if (compareSet.has(node.index)) cell.classList.add("compare");
  if (swapSet.has(node.index)) cell.classList.add("swap");
  block.appendChild(cell);

  if (node.left >= 0 || node.right >= 0) {
    const children = document.createElement("div");
    children.className = "heap-tree-children";
    if (node.left >= 0) {
      children.appendChild(heapTreeBranch(snap, node.left, "L", compareSet, swapSet));
    }
    if (node.right >= 0) {
      children.appendChild(heapTreeBranch(snap, node.right, "R", compareSet, swapSet));
    }
    block.appendChild(children);
  }
  return block;
}

/** Ветка дерева кучи: метка L/R и вложенный узел. */
function heapTreeBranch(
  snap: HeapSnapshot,
  child: number,
  side: string,
  compareSet: Set<number>,
  swapSet: Set<number>,
): HTMLElement {
  const branch = document.createElement("div");
  branch.className = "heap-tree-branch";
  const label = document.createElement("div");
  label.className = "heap-tree-branch-label";
  label.textContent = side;
  branch.appendChild(label);
  branch.appendChild(heapTreeNode(snap, child, compareSet, swapSet));
  return branch;
}

// Ветка kind="dijkstra": снимок Дейкстры маршрута /api/run/dijkstra
// (зеркало render.DijkstraSnapshot). Взвешенная топология и список
// смежности копируются в каждый кадр; состояние шага — расстояния, предки,
// порядок обработки, активная вершина/ребро с исходом релаксации,
// актуальная/устаревшая запись кучи, очередь пар (distance, vertex), путь и
// итог.

/** Проверка целого поля снимка Дейкстры. */
function dijkstraInt(value: unknown, field: string): number {
  if (typeof value !== "number" || !Number.isInteger(value)) {
    throw new Error(`снимок Дейкстры: поле ${field} должно быть целым числом`);
  }
  return value;
}

/** Внутренний помощник: бросает, если снимок не похож на снимок Дейкстры. */
function asDijkstraSnapshot(data: unknown): DijkstraSnapshot {
  if (data === null || typeof data !== "object") {
    throw new Error("снимок не объект");
  }
  const obj = data as Record<string, unknown>;
  if (typeof obj.directed !== "boolean") {
    throw new Error("снимок Дейкстры: поле directed должно быть булевым");
  }
  if (!Array.isArray(obj.vertices)) {
    throw new Error("снимок Дейкстры: поле vertices должно быть массивом");
  }
  const ids = new Set<number>();
  for (const v of obj.vertices) {
    if (v === null || typeof v !== "object") {
      throw new Error("снимок Дейкстры: каждая вершина — объект {id, x, y}");
    }
    const vertex = v as Record<string, unknown>;
    const id = dijkstraInt(vertex.id, "vertices.id");
    if (id < 0) {
      throw new Error("снимок Дейкстры: id вершины должен быть неотрицательным целым");
    }
    if (ids.has(id)) {
      throw new Error("снимок Дейкстры: идентификаторы вершин должны быть уникальными");
    }
    ids.add(id);
    for (const field of ["x", "y"] as const) {
      if (typeof vertex[field] !== "number" || !Number.isFinite(vertex[field] as number)) {
        throw new Error(`снимок Дейкстры: поле ${field} вершины должно быть конечным числом`);
      }
    }
  }
  for (let i = 0; i < ids.size; i++) {
    if (!ids.has(i)) {
      throw new Error("снимок Дейкстры: вершины должны быть пронумерованы подряд 0..n-1");
    }
  }
  const n = ids.size;

  if (typeof obj.start !== "number" || !Number.isInteger(obj.start) || !ids.has(obj.start)) {
    throw new Error("снимок Дейкстры: поле start должно быть идентификатором вершины");
  }
  if (
    typeof obj.target !== "number" ||
    !Number.isInteger(obj.target) ||
    !(obj.target === -1 || ids.has(obj.target))
  ) {
    throw new Error("снимок Дейкстры: поле target должно быть идентификатором вершины или -1");
  }

  if (!Array.isArray(obj.edges)) {
    throw new Error("снимок Дейкстры: поле edges должно быть массивом");
  }
  for (const e of obj.edges) {
    if (e === null || typeof e !== "object") {
      throw new Error("снимок Дейкстры: каждое ребро — объект {from, to, weight}");
    }
    const edge = e as Record<string, unknown>;
    for (const field of ["from", "to"] as const) {
      if (
        typeof edge[field] !== "number" ||
        !Number.isInteger(edge[field]) ||
        !ids.has(edge[field] as number)
      ) {
        throw new Error(`снимок Дейкстры: поле ${field} ребра должно быть идентификатором вершины`);
      }
    }
    if (dijkstraInt(edge.weight, "edges.weight") < 0) {
      throw new Error("снимок Дейкстры: вес ребра должен быть неотрицательным целым");
    }
  }

  if (!Array.isArray(obj.adjacencyList) || obj.adjacencyList.length !== n) {
    throw new Error(
      "снимок Дейкстры: поле adjacencyList должно быть массивом длины числа вершин",
    );
  }
  for (const row of obj.adjacencyList) {
    if (!Array.isArray(row)) {
      throw new Error("снимок Дейкстры: каждая строка списка смежности должна быть массивом");
    }
    let prev = -1;
    for (const entry of row) {
      if (entry === null || typeof entry !== "object") {
        throw new Error("снимок Дейкстры: запись списка смежности — объект {vertex, weight}");
      }
      const adj = entry as Record<string, unknown>;
      const vertex = dijkstraInt(adj.vertex, "adjacencyList.vertex");
      if (!ids.has(vertex)) {
        throw new Error("снимок Дейкстры: сосед должен быть идентификатором вершины");
      }
      if (vertex <= prev) {
        throw new Error(
          "снимок Дейкстры: соседи в списке смежности должны идти по возрастанию номеров",
        );
      }
      prev = vertex;
      if (dijkstraInt(adj.weight, "adjacencyList.weight") < 0) {
        throw new Error("снимок Дейкстры: вес в списке смежности должен быть неотрицательным целым");
      }
    }
  }

  if (!Array.isArray(obj.dist) || obj.dist.length !== n) {
    throw new Error("снимок Дейкстры: поле dist должно быть массивом длины числа вершин");
  }
  for (const d of obj.dist) {
    if (typeof d !== "number" || !Number.isInteger(d) || d < -1) {
      throw new Error("снимок Дейкстры: значения dist — целые не меньше -1 (-1 — не достигнута)");
    }
  }

  if (!Array.isArray(obj.prev) || obj.prev.length !== n) {
    throw new Error("снимок Дейкстры: поле prev должно быть массивом длины числа вершин");
  }
  for (const p of obj.prev) {
    if (typeof p !== "number" || !Number.isInteger(p) || !(p === -1 || ids.has(p))) {
      throw new Error("снимок Дейкстры: предок — идентификатор вершины или -1");
    }
  }

  if (!Array.isArray(obj.processed)) {
    throw new Error("снимок Дейкстры: поле processed должно быть массивом");
  }
  const processedSeen = new Set<number>();
  for (const v of obj.processed) {
    if (typeof v !== "number" || !Number.isInteger(v) || !ids.has(v)) {
      throw new Error("снимок Дейкстры: обработанные вершины — идентификаторы вершин");
    }
    if (processedSeen.has(v)) {
      throw new Error("снимок Дейкстры: вершина обрабатывается не более одного раза");
    }
    processedSeen.add(v);
  }

  const active = dijkstraInt(obj.active, "active");
  if (active !== -1 && !ids.has(active)) {
    throw new Error("снимок Дейкстры: поле active должно быть идентификатором вершины или -1");
  }

  let edgeCheck: DijkstraEdgeCheck | null = null;
  if (obj.edgeCheck !== null) {
    if (obj.edgeCheck === undefined || typeof obj.edgeCheck !== "object") {
      throw new Error(
        "снимок Дейкстры: поле edgeCheck должно быть null или объектом {from, to, weight, candidate, relaxed}",
      );
    }
    const check = obj.edgeCheck as Record<string, unknown>;
    for (const field of ["from", "to"] as const) {
      if (
        typeof check[field] !== "number" ||
        !Number.isInteger(check[field]) ||
        !ids.has(check[field] as number)
      ) {
        throw new Error(
          `снимок Дейкстры: поле ${field} edgeCheck должно быть идентификатором вершины`,
        );
      }
    }
    const weight = dijkstraInt(check.weight, "edgeCheck.weight");
    const candidate = dijkstraInt(check.candidate, "edgeCheck.candidate");
    if (weight < 0 || candidate < 0) {
      throw new Error("снимок Дейкстры: weight и candidate релаксации неотрицательны");
    }
    if (typeof check.relaxed !== "boolean") {
      throw new Error("снимок Дейкстры: поле edgeCheck.relaxed должно быть булевым");
    }
    edgeCheck = {
      from: check.from as number,
      to: check.to as number,
      weight,
      candidate,
      relaxed: check.relaxed,
    };
  }

  let entry: DijkstraSnapshot["entry"] = null;
  if (obj.entry !== null) {
    if (obj.entry === undefined || typeof obj.entry !== "object") {
      throw new Error(
        "снимок Дейкстры: поле entry должно быть null или объектом {distance, vertex, stale}",
      );
    }
    const raw = obj.entry as Record<string, unknown>;
    const distance = dijkstraInt(raw.distance, "entry.distance");
    const vertex = dijkstraInt(raw.vertex, "entry.vertex");
    if (distance < 0 || !ids.has(vertex)) {
      throw new Error("снимок Дейкстры: запись кучи требует неотрицательного distance и вершины");
    }
    if (typeof raw.stale !== "boolean") {
      throw new Error("снимок Дейкстры: поле entry.stale должно быть булевым");
    }
    entry = { distance, vertex, stale: raw.stale };
  }

  if (!Array.isArray(obj.heap)) {
    throw new Error("снимок Дейкстры: поле heap должно быть массивом");
  }
  const heap: DijkstraHeapEntry[] = [];
  for (const item of obj.heap) {
    if (item === null || typeof item !== "object") {
      throw new Error("снимок Дейкстры: запись кучи — объект {distance, vertex}");
    }
    const raw = item as Record<string, unknown>;
    const distance = dijkstraInt(raw.distance, "heap.distance");
    const vertex = dijkstraInt(raw.vertex, "heap.vertex");
    if (distance < 0 || !ids.has(vertex)) {
      throw new Error("снимок Дейкстры: запись кучи требует неотрицательного distance и вершины");
    }
    heap.push({ distance, vertex });
  }

  if (!Array.isArray(obj.path)) {
    throw new Error("снимок Дейкстры: поле path должно быть массивом");
  }
  for (const v of obj.path) {
    if (typeof v !== "number" || !Number.isInteger(v) || !ids.has(v)) {
      throw new Error("снимок Дейкстры: путь состоит из идентификаторов вершин");
    }
  }

  if (typeof obj.operation !== "string") {
    throw new Error("снимок Дейкстры: поле operation должно быть строкой");
  }
  if (typeof obj.result !== "string") {
    throw new Error("снимок Дейкстры: поле result должно быть строкой");
  }

  return { ...obj, edgeCheck, entry, heap } as unknown as DijkstraSnapshot;
}

/** Является ли кадр снимком Дейкстры с допустимыми полями. */
export function isDijkstraFrame(frame: Frame): boolean {
  if (frame.kind !== KIND_DIJKSTRA) return false;
  try {
    asDijkstraSnapshot(frame.data);
    return true;
  } catch {
    return false;
  }
}

/**
 * Ветка kind="dijkstra": рисует взвешенную топологию на круговой раскладке,
 * подсветки активной вершины/ребра, путь, а также панели расстояний и
 * предков, порядка обработки, записи кучи и очереди приоритетов. Кадр
 * самодостаточен — перерисовывается целиком.
 */
function renderDijkstra(snap: DijkstraSnapshot, containerEl: HTMLElement): void {
  const wrap = document.createElement("div");
  wrap.className = "dijkstra";

  const caption = document.createElement("div");
  caption.className = "operation";
  caption.textContent =
    snap.operation === "" ? "Исходное состояние" : `Шаг: ${snap.operation}`;
  wrap.appendChild(caption);

  const mode = document.createElement("div");
  mode.className = "dijkstra-mode";
  const targetNote = snap.target >= 0 ? ` · цель: ${snap.target}` : "";
  mode.textContent = `Дейкстра · граф ${snap.directed ? "ориентированный" : "неориентированный"} · старт: ${snap.start}${targetNote}`;
  wrap.appendChild(mode);

  if (snap.result !== "") {
    const result = document.createElement("div");
    result.className = "dijkstra-result";
    result.textContent = `Результат: ${snap.result}`;
    result.dataset.result = snap.result;
    wrap.appendChild(result);
  }

  if (snap.path.length > 0) {
    const path = document.createElement("div");
    path.className = "dijkstra-path";
    path.textContent = `Кратчайший путь: ${snap.path.join(" → ")}`;
    wrap.appendChild(path);
  }

  if (snap.edgeCheck !== null) {
    const edge = document.createElement("div");
    edge.className = "dijkstra-edge-check";
    edge.textContent = `Релаксация ребра ${snap.edgeCheck.from}→${snap.edgeCheck.to} (вес ${snap.edgeCheck.weight}): кандидат ${snap.edgeCheck.candidate} — ${snap.edgeCheck.relaxed ? "улучшение, расстояние и предок обновлены" : "без изменений"}`;
    edge.dataset.relaxed = String(snap.edgeCheck.relaxed);
    wrap.appendChild(edge);
  }

  if (snap.entry !== null) {
    const entry = document.createElement("div");
    entry.className = "dijkstra-entry";
    entry.dataset.stale = String(snap.entry.stale);
    entry.dataset.vertex = String(snap.entry.vertex);
    entry.textContent = snap.entry.stale
      ? `Устаревшая запись кучи: (${snap.entry.distance}, ${snap.entry.vertex}) — пропущена`
      : `Запись кучи: (${snap.entry.distance}, ${snap.entry.vertex})`;
    wrap.appendChild(entry);
  }

  wrap.appendChild(dijkstraCanvas(snap));

  const processed = document.createElement("div");
  processed.className = "dijkstra-processed";
  processed.textContent =
    snap.processed.length > 0
      ? `Порядок обработки: ${snap.processed.join(" → ")}`
      : "Порядок обработки: пока пуст";
  wrap.appendChild(processed);

  const distances = document.createElement("div");
  distances.className = "dijkstra-distances";
  const distLabel = document.createElement("div");
  distLabel.className = "graph-representation-label";
  distLabel.textContent = "Расстояния и предки:";
  distances.appendChild(distLabel);
  snap.dist.forEach((d, v) => {
    const item = document.createElement("span");
    item.className = "dijkstra-dist-item";
    item.dataset.vertex = String(v);
    item.dataset.dist = String(d);
    item.dataset.prev = String(snap.prev[v]);
    item.textContent = `${v}: ${d} (предок ${snap.prev[v]})`;
    distances.appendChild(item);
  });
  wrap.appendChild(distances);

  const heap = document.createElement("div");
  heap.className = "dijkstra-heap";
  const heapLabel = document.createElement("div");
  heapLabel.className = "graph-representation-label";
  heapLabel.textContent = "Очередь приоритетов (distance, vertex):";
  heap.appendChild(heapLabel);
  if (snap.heap.length === 0) {
    const empty = document.createElement("div");
    empty.className = "dijkstra-heap-empty";
    empty.textContent = "Куча пуста";
    heap.appendChild(empty);
  } else {
    const items = document.createElement("div");
    items.className = "dijkstra-heap-items";
    snap.heap.forEach((item) => {
      const cell = document.createElement("span");
      cell.className = "cell dijkstra-heap-item";
      cell.dataset.distance = String(item.distance);
      cell.dataset.vertex = String(item.vertex);
      cell.textContent = `(${item.distance}, ${item.vertex})`;
      items.appendChild(cell);
    });
    heap.appendChild(items);
  }
  wrap.appendChild(heap);

  containerEl.replaceChildren(wrap);
}

/** Масштаб ячейки вершины Дейкстры: активная 1.1 старше обработанной 1.05. */
function dijkstraNodeScale(snap: DijkstraSnapshot, id: number): number {
  if (snap.active === id) return GRAPH_NODE_ACTIVE_SCALE;
  if (snap.processed.includes(id)) return GRAPH_NODE_VISITED_SCALE;
  return 1;
}

/** Холст Дейкстры: SVG-рёбра с весами и вершины с расстояниями. */
function dijkstraCanvas(snap: DijkstraSnapshot): HTMLElement {
  const canvas = document.createElement("div");
  canvas.className = "graph-canvas dijkstra-canvas";

  const byId = new Map(snap.vertices.map((v) => [v.id, v]));
  const svg = document.createElementNS(GRAPH_SVG_NS, "svg");
  svg.setAttribute("viewBox", "0 0 100 100");
  svg.setAttribute("class", "graph-edges");
  if (snap.directed) {
    const defs = document.createElementNS(GRAPH_SVG_NS, "defs");
    const marker = document.createElementNS(GRAPH_SVG_NS, "marker");
    marker.setAttribute("id", "dijkstra-arrow");
    marker.setAttribute("viewBox", "0 0 10 10");
    marker.setAttribute("refX", "10");
    marker.setAttribute("refY", "5");
    marker.setAttribute("markerUnits", "userSpaceOnUse");
    marker.setAttribute("markerWidth", "4");
    marker.setAttribute("markerHeight", "4");
    marker.setAttribute("orient", "auto-start-reverse");
    const path = document.createElementNS(GRAPH_SVG_NS, "path");
    path.setAttribute("d", "M 0 0 L 10 5 L 0 10 z");
    marker.appendChild(path);
    defs.appendChild(marker);
    svg.appendChild(defs);
  }

  for (const e of snap.edges) {
    const from = byId.get(e.from) as DijkstraSnapshot["vertices"][number];
    const to = byId.get(e.to) as DijkstraSnapshot["vertices"][number];
    let shape: SVGElement;
    if (e.from === e.to) {
      shape = document.createElementNS(GRAPH_SVG_NS, "path");
      shape.setAttribute("d", graphSelfLoopPath(from));
    } else {
      const line = document.createElementNS(GRAPH_SVG_NS, "line");
      const [x1, y1] = graphPt(from);
      const [tx, ty] = graphPt(to);
      let x2 = tx;
      let y2 = ty;
      if (snap.directed) {
        // Остриё marker-end стоит в конце линии: без обрезки у границы
        // ячейки цели стрелка прячется под непрозрачной вершиной.
        const dx = tx - x1;
        const dy = ty - y1;
        const len = Math.hypot(dx, dy);
        if (len > 0) {
          const ux = dx / len;
          const uy = dy / len;
          const half = GRAPH_NODE_HALF_SIDE * dijkstraNodeScale(snap, e.to);
          const trim = Math.min(half / Math.max(Math.abs(ux), Math.abs(uy)), len / 2);
          x2 = tx - ux * trim;
          y2 = ty - uy * trim;
        }
      }
      line.setAttribute("x1", String(x1));
      line.setAttribute("y1", String(y1));
      line.setAttribute("x2", String(x2));
      line.setAttribute("y2", String(y2));
      shape = line;
    }
    shape.setAttribute("class", "graph-edge dijkstra-edge");
    shape.setAttribute("vector-effect", "non-scaling-stroke");
    shape.dataset.edge = `${e.from}-${e.to}`;
    shape.dataset.weight = String(e.weight);
    if (
      snap.edgeCheck !== null &&
      ((snap.edgeCheck.from === e.from && snap.edgeCheck.to === e.to) ||
        (!snap.directed && snap.edgeCheck.from === e.to && snap.edgeCheck.to === e.from))
    ) {
      shape.classList.add("active");
      shape.dataset.state = snap.edgeCheck.relaxed ? "relaxed" : "unchanged";
    }
    if (snap.directed) {
      shape.setAttribute("marker-end", "url(#dijkstra-arrow)");
    }
    svg.appendChild(shape);

    const [mx, my] = dijkstraWeightLabelPoint(from, to);
    const label = document.createElementNS(GRAPH_SVG_NS, "text");
    label.setAttribute("class", "dijkstra-weight");
    label.setAttribute("x", String(mx));
    label.setAttribute("y", String(my));
    label.setAttribute("text-anchor", "middle");
    label.textContent = String(e.weight);
    label.dataset.edge = `${e.from}-${e.to}`;
    svg.appendChild(label);
  }
  canvas.appendChild(svg);

  const onPath = new Set(snap.path);
  const processedSet = new Set(snap.processed);
  for (const v of snap.vertices) {
    const cell = document.createElement("div");
    cell.className = "cell graph-node dijkstra-node";
    cell.dataset.id = String(v.id);
    cell.dataset.dist = String(snap.dist[v.id]);
    cell.dataset.prev = String(snap.prev[v.id]);
    cell.textContent = String(v.id);
    const [left, top] = graphPt(v);
    cell.style.left = `${left}%`;
    cell.style.top = `${top}%`;
    cell.style.transform = `translate(-50%, -50%) scale(${dijkstraNodeScale(snap, v.id)})`;
    if (snap.active === v.id) cell.classList.add("active");
    if (processedSet.has(v.id)) cell.classList.add("visited");
    if (onPath.has(v.id)) cell.classList.add("on-path");
    canvas.appendChild(cell);
  }
  return canvas;
}

/** Точка подписи веса: середина ребра, чуть смещённая от линии. */
function dijkstraWeightLabelPoint(
  from: { x: number; y: number },
  to: { x: number; y: number },
): [number, number] {
  const [x1, y1] = graphPt(from);
  const [x2, y2] = graphPt(to);
  if (from.x === to.x && from.y === to.y) {
    // Петля: подпись снаружи вершины в направлении от центра раскладки.
    return [x1 + from.x * 18, y1 + from.y * 18];
  }
  return [(x1 + x2) / 2, (y1 + y2) / 2 - 1.5];
}

// Ветка kind="levenshtein": снимок расстояния Левенштейна маршрута
// /api/run/levenshtein (зеркало render.LevenshteinSnapshot). Source/target и
// полная DP-таблица копируются в каждый кадр; состояние шага — фаза,
// активная ячейка, кандидаты, выбранная операция, путь обратного прохода и
// итоговый edit script.

/** Операции edit script — закрытое множество снимка Левенштейна. */
const LEVENSHTEIN_OPS = ["match", "replace", "insert", "delete"] as const;

/** Русские подписи фаз кадра Левенштейна. */
const LEVENSHTEIN_PHASE_LABELS: Record<LevenshteinPhase, string> = {
  base: "базовые случаи",
  fill: "заполнение таблицы",
  backtrack: "обратный проход",
  result: "итог",
};

/** Русские подписи операций Левенштейна. */
const LEVENSHTEIN_OP_LABELS: Record<string, string> = {
  match: "совпадение",
  replace: "замена",
  insert: "вставка",
  delete: "удаление",
};

/** Целое поле снимка Левенштейна. */
function levenshteinInt(value: unknown, field: string): number {
  if (typeof value !== "number" || !Number.isInteger(value)) {
    throw new Error(`снимок Левенштейна: поле ${field} должно быть целым числом`);
  }
  return value;
}

/** Является ли значение одной Unicode rune (или пустой строкой). */
function isLevenshteinRune(value: unknown, allowEmpty: boolean, field: string): string {
  if (typeof value !== "string") {
    throw new Error(`снимок Левенштейна: поле ${field} должно быть строкой`);
  }
  const runes = Array.from(value);
  if (runes.length > 1 || (!allowEmpty && runes.length !== 1)) {
    throw new Error(`снимок Левенштейна: поле ${field} должно быть одной rune`);
  }
  // Суррогат-одиночка тоже даёт Array.from(...).length === 1, но не является
  // Unicode scalar value; снимок сервера всегда валиден — проверяем явно.
  for (let i = 0; i < value.length; i++) {
    const code = value.charCodeAt(i);
    if (code >= 0xd800 && code <= 0xdbff) {
      const next = value.charCodeAt(i + 1);
      if (!(next >= 0xdc00 && next <= 0xdfff)) {
        throw new Error(`снимок Левенштейна: поле ${field} содержит одиночную UTF-16 surrogate`);
      }
      i++;
    } else if (code >= 0xdc00 && code <= 0xdfff) {
      throw new Error(`снимок Левенштейна: поле ${field} содержит одиночную UTF-16 surrogate`);
    }
  }
  return value;
}

/** Проверка операции снимка Левенштейна (пустая строка — операция не задана). */
function isLevenshteinOp(value: unknown, allowEmpty: boolean): value is string {
  if (typeof value !== "string") return false;
  if (value === "") return allowEmpty;
  return (LEVENSHTEIN_OPS as readonly string[]).includes(value);
}

/** Внутренний помощник: бросает, если снимок не похож на снимок Левенштейна. */
function asLevenshteinSnapshot(data: unknown): LevenshteinSnapshot {
  if (data === null || typeof data !== "object") {
    throw new Error("снимок не объект");
  }
  const obj = data as Record<string, unknown>;

  if (!Array.isArray(obj.source)) {
    throw new Error("снимок Левенштейна: поле source должно быть массивом");
  }
  const source = obj.source.map((r, i) => isLevenshteinRune(r, true, `source[${i}]`));
  if (!Array.isArray(obj.target)) {
    throw new Error("снимок Левенштейна: поле target должно быть массивом");
  }
  const target = obj.target.map((r, i) => isLevenshteinRune(r, true, `target[${i}]`));

  const rows = source.length + 1;
  const cols = target.length + 1;
  if (!Array.isArray(obj.table) || obj.table.length !== rows) {
    throw new Error(
      `снимок Левенштейна: поле table должно быть массивом длины ${rows}`,
    );
  }
  const table: LevenshteinCell[][] = obj.table.map((row, i) => {
    if (!Array.isArray(row) || row.length !== cols) {
      throw new Error(
        `снимок Левенштейна: строка table[${i}] должна быть массивом длины ${cols}`,
      );
    }
    return row.map((raw, j) => {
      if (raw === null || typeof raw !== "object") {
        throw new Error(
          `снимок Левенштейна: ячейка table[${i}][${j}] — объект {value, known}`,
        );
      }
      const cell = raw as Record<string, unknown>;
      const value = levenshteinInt(cell.value, `table[${i}][${j}].value`);
      if (value < 0) {
        throw new Error(`снимок Левенштейна: значение table[${i}][${j}] не может быть отрицательным`);
      }
      if (typeof cell.known !== "boolean") {
        throw new Error(`снимок Левенштейна: поле table[${i}][${j}].known должно быть булевым`);
      }
      return { value, known: cell.known };
    });
  });

  if (
    typeof obj.phase !== "string" ||
    !(LEVENSHTEIN_PHASES as readonly string[]).includes(obj.phase)
  ) {
    throw new Error(
      `снимок Левенштейна: поле phase должно быть одним из ${LEVENSHTEIN_PHASES.join(", ")}`,
    );
  }
  const phase = obj.phase as LevenshteinPhase;

  let active: LevenshteinCellRef | null = null;
  if (obj.active !== null) {
    if (obj.active === undefined || typeof obj.active !== "object") {
      throw new Error("снимок Левенштейна: поле active должно быть null или объектом {i, j}");
    }
    const raw = obj.active as Record<string, unknown>;
    const i = levenshteinInt(raw.i, "active.i");
    const j = levenshteinInt(raw.j, "active.j");
    if (i < 0 || i >= rows || j < 0 || j >= cols) {
      throw new Error(`снимок Левенштейна: активная ячейка (${i}, ${j}) вне таблицы`);
    }
    active = { i, j };
  }

  let candidates: LevenshteinCandidates | null = null;
  if (obj.candidates !== null) {
    if (obj.candidates === undefined || typeof obj.candidates !== "object") {
      throw new Error(
        "снимок Левенштейна: поле candidates должно быть null или объектом {delete, insert, diag, diagOp}",
      );
    }
    const raw = obj.candidates as Record<string, unknown>;
    const del = levenshteinInt(raw.delete, "candidates.delete");
    const ins = levenshteinInt(raw.insert, "candidates.insert");
    const diag = levenshteinInt(raw.diag, "candidates.diag");
    if (del < 0 || ins < 0 || diag < 0) {
      throw new Error("снимок Левенштейна: кандидаты не могут быть отрицательными");
    }
    if (raw.diagOp !== "match" && raw.diagOp !== "replace") {
      throw new Error("снимок Левенштейна: поле candidates.diagOp должно быть match или replace");
    }
    candidates = { delete: del, insert: ins, diag, diagOp: raw.diagOp };
  }

  if (!isLevenshteinOp(obj.chosen, true)) {
    throw new Error(
      `снимок Левенштейна: поле chosen должно быть операцией (${LEVENSHTEIN_OPS.join(", ")}) или пустым`,
    );
  }

  if (!Array.isArray(obj.path)) {
    throw new Error("снимок Левенштейна: поле path должно быть массивом");
  }
  const path: LevenshteinPathStep[] = obj.path.map((raw, k) => {
    if (raw === null || typeof raw !== "object") {
      throw new Error(`снимок Левенштейна: переход path[${k}] — объект`);
    }
    const step = raw as Record<string, unknown>;
    const i = levenshteinInt(step.i, `path[${k}].i`);
    const j = levenshteinInt(step.j, `path[${k}].j`);
    const nextI = levenshteinInt(step.nextI, `path[${k}].nextI`);
    const nextJ = levenshteinInt(step.nextJ, `path[${k}].nextJ`);
    if (i < 0 || i >= rows || j < 0 || j >= cols || nextI < 0 || nextI >= rows || nextJ < 0 || nextJ >= cols) {
      throw new Error(`снимок Левенштейна: переход path[${k}] вне таблицы`);
    }
    if (!isLevenshteinOp(step.op, false)) {
      throw new Error(`снимок Левенштейна: операция path[${k}].op неизвестна`);
    }
    return {
      i,
      j,
      op: step.op,
      a: isLevenshteinRune(step.a, true, `path[${k}].a`),
      b: isLevenshteinRune(step.b, true, `path[${k}].b`),
      nextI,
      nextJ,
    };
  });

  const distance = levenshteinInt(obj.distance, "distance");
  if (distance < -1) {
    throw new Error("снимок Левенштейна: поле distance не меньше -1");
  }

  if (!Array.isArray(obj.script)) {
    throw new Error("снимок Левенштейна: поле script должно быть массивом");
  }
  const script: LevenshteinScriptStep[] = obj.script.map((raw, k) => {
    if (raw === null || typeof raw !== "object") {
      throw new Error(`снимок Левенштейна: операция script[${k}] — объект {op, a, b}`);
    }
    const step = raw as Record<string, unknown>;
    if (!isLevenshteinOp(step.op, false)) {
      throw new Error(`снимок Левенштейна: операция script[${k}].op неизвестна`);
    }
    return {
      op: step.op,
      a: isLevenshteinRune(step.a, true, `script[${k}].a`),
      b: isLevenshteinRune(step.b, true, `script[${k}].b`),
    };
  });

  return {
    source,
    target,
    table,
    phase,
    active,
    candidates,
    chosen: obj.chosen,
    path,
    distance,
    script,
  };
}

/** Является ли кадр снимком Левенштейна с допустимыми полями. */
export function isLevenshteinFrame(frame: Frame): boolean {
  if (frame.kind !== KIND_LEVENSHTEIN) return false;
  try {
    asLevenshteinSnapshot(frame.data);
    return true;
  } catch {
    return false;
  }
}

/** Подпись операции script: «replace a→b» / «insert b» / «delete a». */
function levenshteinScriptLabel(step: LevenshteinScriptStep): string {
  const label = LEVENSHTEIN_OP_LABELS[step.op] ?? step.op;
  if (step.a !== "" && step.b !== "") return `${label} ${step.a}→${step.b}`;
  if (step.a !== "") return `${label} ${step.a}`;
  if (step.b !== "") return `${label} ${step.b}`;
  return label;
}

/** Подпись последовательности rune: «cat»; пустая — «∅». */
function levenshteinRunesLabel(runes: string[]): string {
  return runes.length === 0 ? "∅" : runes.join("");
}

/**
 * Ветка kind="levenshtein": source/target, DP-таблица с неизвестными
 * ячейками, подсветка активной ячейки и пути обратного прохода, кандидаты и
 * выбранная операция шага, итоговые расстояние и edit script. Кадр
 * самодостаточен — перерисовывается целиком.
 */
function renderLevenshtein(snap: LevenshteinSnapshot, containerEl: HTMLElement): void {
  const wrap = document.createElement("div");
  wrap.className = "levenshtein";

  const caption = document.createElement("div");
  caption.className = "levenshtein-phase";
  caption.dataset.phase = snap.phase;
  caption.textContent = `Фаза: ${LEVENSHTEIN_PHASE_LABELS[snap.phase]}`;
  wrap.appendChild(caption);

  const mode = document.createElement("div");
  mode.className = "levenshtein-mode";
  mode.textContent = `Источник: ${levenshteinRunesLabel(snap.source)} → цель: ${levenshteinRunesLabel(snap.target)}`;
  wrap.appendChild(mode);

  if (snap.active !== null) {
    const { i, j } = snap.active;
    const cell = snap.table[i][j];
    const active = document.createElement("div");
    active.className = "levenshtein-active";
    active.dataset.i = String(i);
    active.dataset.j = String(j);
    active.textContent = `Активная ячейка D[${i}][${j}]${cell.known ? ` = ${cell.value}` : " (ещё не вычислена)"}`;
    wrap.appendChild(active);
  }

  if (snap.candidates !== null) {
    const candidates = document.createElement("div");
    candidates.className = "levenshtein-candidates";
    candidates.dataset.delete = String(snap.candidates.delete);
    candidates.dataset.insert = String(snap.candidates.insert);
    candidates.dataset.diag = String(snap.candidates.diag);
    candidates.dataset.diagOp = snap.candidates.diagOp;
    candidates.textContent = `Кандидаты: удаление ${snap.candidates.delete} · вставка ${snap.candidates.insert} · диагональ ${snap.candidates.diag} (${LEVENSHTEIN_OP_LABELS[snap.candidates.diagOp] ?? snap.candidates.diagOp})`;
    wrap.appendChild(candidates);
  }

  if (snap.chosen !== "") {
    const chosen = document.createElement("div");
    chosen.className = "levenshtein-chosen";
    chosen.dataset.chosen = snap.chosen;
    chosen.textContent = `Выбранная операция: ${LEVENSHTEIN_OP_LABELS[snap.chosen] ?? snap.chosen}`;
    wrap.appendChild(chosen);
  }

  wrap.appendChild(levenshteinTable(snap));

  if (snap.path.length > 0) {
    const path = document.createElement("div");
    path.className = "levenshtein-path";
    const cells = snap.path.map((step) => `(${step.i},${step.j})`);
    const last = snap.path[snap.path.length - 1];
    cells.push(`(${last.nextI},${last.nextJ})`);
    const ops = snap.path.map((step) => {
      const label = LEVENSHTEIN_OP_LABELS[step.op] ?? step.op;
      if (step.a !== "" && step.b !== "") return `${label} ${step.a}→${step.b}`;
      if (step.a !== "") return `${label} ${step.a}`;
      if (step.b !== "") return `${label} ${step.b}`;
      return label;
    });
    path.textContent = `Путь обратного прохода: ${cells.join(" → ")} · операции: ${ops.join(", ")}`;
    wrap.appendChild(path);
  }

  if (snap.distance >= 0) {
    const result = document.createElement("div");
    result.className = "levenshtein-result";
    result.dataset.distance = String(snap.distance);
    result.textContent = `Расстояние: ${snap.distance}`;
    wrap.appendChild(result);

    const script = document.createElement("div");
    script.className = "levenshtein-script";
    script.textContent =
      snap.script.length === 0
        ? "Edit script: пусто"
        : `Edit script: ${snap.script.map(levenshteinScriptLabel).join(", ")}`;
    wrap.appendChild(script);
  }

  containerEl.replaceChildren(wrap);
}

/**
 * DP-таблица Левенштейна: заголовки — rune source/target (∅ — пустой
 * префикс), ячейки — значение известной или маркер неизвестной; активная
 * ячейка и клетки пути обратного прохода подсвечены.
 */
function levenshteinTable(snap: LevenshteinSnapshot): HTMLElement {
  const table = document.createElement("table");
  table.className = "levenshtein-table";

  const active = snap.active === null ? "" : `${snap.active.i},${snap.active.j}`;
  const pathCells = new Set<string>();
  for (const step of snap.path) {
    pathCells.add(`${step.i},${step.j}`);
    pathCells.add(`${step.nextI},${step.nextJ}`);
  }

  const head = document.createElement("thead");
  const headRow = document.createElement("tr");
  const corner = document.createElement("th");
  corner.textContent = "D";
  headRow.appendChild(corner);
  const emptyTarget = document.createElement("th");
  emptyTarget.className = "levenshtein-header";
  emptyTarget.textContent = "∅";
  headRow.appendChild(emptyTarget);
  for (const rune of snap.target) {
    const th = document.createElement("th");
    th.className = "levenshtein-header";
    th.textContent = rune;
    headRow.appendChild(th);
  }
  head.appendChild(headRow);
  table.appendChild(head);

  const body = document.createElement("tbody");
  for (let i = 0; i <= snap.source.length; i++) {
    const row = document.createElement("tr");
    const header = document.createElement("th");
    header.className = "levenshtein-header";
    header.textContent = i === 0 ? "∅" : snap.source[i - 1];
    row.appendChild(header);
    for (let j = 0; j <= snap.target.length; j++) {
      const cell = snap.table[i][j];
      const td = document.createElement("td");
      td.className = "levenshtein-cell";
      td.dataset.i = String(i);
      td.dataset.j = String(j);
      td.dataset.known = String(cell.known);
      td.dataset.value = String(cell.value);
      if (cell.known) {
        td.classList.add("known");
        td.textContent = String(cell.value);
      } else {
        td.classList.add("unknown");
        td.textContent = "·";
      }
      if (`${i},${j}` === active) td.classList.add("active");
      if (pathCells.has(`${i},${j}`)) td.classList.add("path");
      row.appendChild(td);
    }
    body.appendChild(row);
  }
  table.appendChild(body);
  return table;
}

/**
 * Отрисовать кадр в DOM. Возвращает true, если кадр был отрисован;
 * false — если kind не поддерживается (тогда узлы остаются нетронутыми).
 */
export function renderFrame(
  frame: Frame,
  explanationEl: HTMLElement,
  arrayEl: HTMLElement,
): boolean {
  if (frame.kind === KIND_TREE) {
    const snap = asTreeSnapshot(frame.data);
    explanationEl.textContent = frame.explanation;
    renderTree(snap, arrayEl);
    return true;
  }
  if (frame.kind === KIND_TRIE) {
    const snap = asTrieSnapshot(frame.data);
    explanationEl.textContent = frame.explanation;
    renderTrie(snap, arrayEl);
    return true;
  }
  if (frame.kind === KIND_GRAPH) {
    const snap = asGraphSnapshot(frame.data);
    explanationEl.textContent = frame.explanation;
    renderGraph(snap, arrayEl);
    return true;
  }
  if (frame.kind === KIND_HEAP) {
    const snap = asHeapSnapshot(frame.data);
    explanationEl.textContent = frame.explanation;
    renderHeap(snap, arrayEl);
    return true;
  }
  if (frame.kind === KIND_DIJKSTRA) {
    const snap = asDijkstraSnapshot(frame.data);
    explanationEl.textContent = frame.explanation;
    renderDijkstra(snap, arrayEl);
    return true;
  }
  if (frame.kind === KIND_LEVENSHTEIN) {
    const snap = asLevenshteinSnapshot(frame.data);
    explanationEl.textContent = frame.explanation;
    renderLevenshtein(snap, arrayEl);
    return true;
  }
  if (frame.kind === KIND_STRUCTURE) {
    const snap = asStructureSnapshot(frame.data);
    explanationEl.textContent = frame.explanation;
    renderStructure(snap, arrayEl);
    return true;
  }
  if (frame.kind === KIND_HASH_TABLE) {
    const snap = asHashTableSnapshot(frame.data);
    explanationEl.textContent = frame.explanation;
    renderHashTable(snap, arrayEl);
    return true;
  }
  if (frame.kind === KIND_SORT) {
    const snap = asSortSnapshot(frame.data);
    explanationEl.textContent = frame.explanation;
    renderSort(snap, arrayEl);
    return true;
  }
  if (frame.kind !== KIND_ARRAY) return false;
  const snap = asArraySnapshot(frame.data);

  explanationEl.textContent = frame.explanation;

  // Пересоздаём массив целиком: кадр самодостаточен, состояние в DOM
  // не накапливаем. Дёшево — до сотен элементов на одной анимации.
  arrayEl.replaceChildren();
  for (let i = 0; i < snap.values.length; i++) {
    const cell = document.createElement("div");
    cell.className = "cell";
    cell.dataset.index = String(i);
    cell.textContent = String(snap.values[i]);

    if (i < snap.low || i > snap.high) cell.classList.add("out");
    if (i === snap.mid) cell.classList.add("mid");
    if (i === snap.foundIndex) cell.classList.add("found");
    if (snap.low !== -1 && snap.high !== -1 && snap.low <= i && i <= snap.high) {
      cell.classList.add("in-range");
    }

    arrayEl.appendChild(cell);
  }
  return true;
}

/**
 * Ветка kind="structure": ряд ячеек — сколько задано capacity, подсветка
 * затронутой ячейки ролью, метки указателей (top у стека, head/tail у
 * очереди). Переключение по snap.structure: "stack", "queue" и "list"
 * рисуются одинаковыми ячейками — у фиксированных структур ряд на всю
 * ёмкость (пустые видны), у списка capacity = len(values), рисуются только
 * заполненные ячейки. У списка при удалении к ряду добавляется одна
 * временная пустая ячейка-надгробие (см. ниже). "linked-list" рисуется
 * своей разновидностью (см. ниже): узлы со стрелками next, разрывы между
 * узлами, указатель head. Новые структуры — новые варианты внутри ветки.
 */
function renderStructure(snap: StructureSnapshot, containerEl: HTMLElement): void {
  const wrap = document.createElement("div");
  wrap.className = "structure";

  const caption = document.createElement("div");
  caption.className = "operation";
  caption.textContent = snap.operation === "" ? "Исходное состояние" : `Операция: ${snap.operation}`;
  wrap.appendChild(caption);

  const row = document.createElement("div");
  if (snap.structure === "linked-list") {
    // Односвязный список: память не непрерывна — узлы со стрелками next
    // и разрывами между ними, никаких адресов.
    row.className = "structure-row linked-list-row";
    renderLinkedListRow(snap, row);
    wrap.appendChild(row);
    containerEl.replaceChildren(wrap);
    return;
  }
  row.className = "structure-row";

  const roleByIndex = new Map(snap.highlights.map((h) => [h.index, h.role]));
  for (let i = 0; i < snap.capacity; i++) {
    const cell = document.createElement("div");
    cell.className = "cell";
    cell.dataset.index = String(i);
    if (i < snap.values.length) {
      cell.textContent = String(snap.values[i]);
      cell.classList.add("filled");
    } else {
      cell.classList.add("empty");
    }
    const role = roleByIndex.get(i);
    if (role !== undefined) cell.classList.add(role); // "added" / "removed" / "shifted"
    if (i === snap.top) cell.classList.add("top");

    // Указатели очереди: метки head/tail под их ячейками (могут совпасть).
    const pointers: string[] = [];
    if (snap.head !== undefined && snap.head !== -1 && i === snap.head) pointers.push("head");
    if (snap.tail !== undefined && snap.tail !== -1 && i === snap.tail) pointers.push("tail");
    if (pointers.length > 0) cell.dataset.pointers = pointers.join(" · ");

    row.appendChild(cell);
  }

  // Временная ячейка-надгробие при удалении из списка: освободившийся индекс
  // находится за концом нового ряда (index === values.length = capacity), так
  // что без этой ячейки роль removed осталась бы невидимой. Рисуем один
  // пустой маркер операции — он не входит в values/capacity снимка и не
  // расширяет capacity; у stack/queue надгробий нет — их освободившиеся
  // ячейки всегда попадают в фиксированный ряд.
  if (snap.structure === "list") {
    for (const h of snap.highlights) {
      if (h.role !== "removed" || h.index !== snap.values.length) continue;
      const ghost = document.createElement("div");
      ghost.className = "cell removed";
      ghost.dataset.index = String(h.index);
      row.appendChild(ghost);
    }
  }

  wrap.appendChild(row);

  containerEl.replaceChildren(wrap);
}

/**
 * Ряд односвязного списка: узлы со стрелкой next между соседями и разрывами
 * (память не непрерывна — это не ряд ячеек слайса); ни адресов памяти, ни
 * скрытой ёмкости — рисуются только существующие узлы (capacity =
 * values.length). Свои роли: visited (обход), relinked (переключение next),
 * found (найдено); added/removed работают как у остальных структур.
 * При удалении рисуется ячейка-надгробие на освободившейся логической
 * позиции: соседние с ней стрелки прерывисты — цепочка идёт мимо узла.
 * Указатели: метка head под узлом 0, tail — под последним узлом.
 */
function renderLinkedListRow(snap: StructureSnapshot, row: HTMLElement): void {
  const roleByIndex = new Map(snap.highlights.map((h) => [h.index, h.role]));
  const ghosts = new Set(
    snap.highlights.filter((h) => h.role === "removed").map((h) => h.index),
  );

  // Ячейка-надгробие на позиции i: узел удалён, его бывшая позиция
  // находится между новым узлами i-1 и i (в конце ряда — был хвост,
  // в начале — была голова).
  const items: Array<{ kind: "ghost" | "node"; index: number }> = [];
  for (let i = 0; i <= snap.values.length; i++) {
    if (ghosts.has(i)) items.push({ kind: "ghost", index: i });
    if (i < snap.values.length) items.push({ kind: "node", index: i });
  }

  items.forEach((item, k) => {
    if (k > 0) {
      const arrow = document.createElement("div");
      arrow.className = "arrow";
      // Стрелка к надгробию или от него: цепочка идёт мимо удалённого узла.
      if (items[k - 1].kind === "ghost" || item.kind === "ghost") {
        arrow.classList.add("skip");
      }
      row.appendChild(arrow);
    }

    const el = document.createElement("div");
    el.dataset.index = String(item.index);
    if (item.kind === "ghost") {
      el.className = "cell removed";
    } else {
      el.className = "cell filled";
      el.textContent = String(snap.values[item.index]);
      const role = roleByIndex.get(item.index);
      if (role !== undefined) el.classList.add(role); // added/visited/relinked/found/removed
      const pointers: string[] = [];
      if (snap.head !== undefined && snap.head !== -1 && item.index === snap.head) {
        pointers.push("head");
      }
      if (snap.tail !== undefined && snap.tail !== -1 && item.index === snap.tail) {
        pointers.push("tail");
      }
      if (pointers.length > 0) el.dataset.pointers = pointers.join(" · ");
    }
    row.appendChild(el);
  });
}

/**
 * Ветка kind="hash-table": каждый ряд — одна корзина; внутри ряда метка
 * индекса корзины и цепочка записей «ключ:значение» со стрелками next
 * (метод цепочек: столько записей, сколько ключей попали в корзину).
 * Пустая корзина рисуется пустым маркером — она сравнивается глазами
 * с соседями, как ряд ячеек у фиксированных структур. Подсветки:
 * выбранная хешированием корзина подчёркивается целиком (selected),
 * живые записи — своей ролью (visited/added/updated/found). Удалённые
 * записи в снимке не живут: они рисуются надгробиями из removed на своих
 * бывших позициях, соседние стрелки — прерывистые (цепочка идёт мимо).
 * Ряды не перетасовываются: индекс корзины — адрес статики, не позиция
 * обхода.
 */
function renderHashTable(snap: HashTableSnapshot, containerEl: HTMLElement): void {
  const wrap = document.createElement("div");
  wrap.className = "hash-table";

  const caption = document.createElement("div");
  caption.className = "operation";
  caption.textContent = snap.operation === "" ? "Исходное состояние" : `Операция: ${snap.operation}`;
  wrap.appendChild(caption);

  const roleByEntry = new Map(
    snap.highlights.map((h) => [`${h.bucket}:${h.position}`, h.role] as const),
  );

  // Надгробия по корзинам: бывшая позиция → удалённая пара.
  const tombstones = new Map<number, Map<number, HashEntryRemoval>>();
  for (const removal of snap.removed) {
    let byBucket = tombstones.get(removal.bucket);
    if (!byBucket) {
      byBucket = new Map();
      tombstones.set(removal.bucket, byBucket);
    }
    byBucket.set(removal.position, removal);
  }

  for (let i = 0; i < snap.bucketCount; i++) {
    const row = document.createElement("div");
    row.className = "hash-table-row";
    row.dataset.bucket = String(i);
    if (i === snap.highlightBucket) row.classList.add("selected");

    const label = document.createElement("div");
    label.className = "bucket-label";
    label.textContent = String(i);
    row.appendChild(label);

    const chain = snap.buckets[i];
    const ghosts = tombstones.get(i);

    // Элементы ряда через сцепку позиций: надгробия встают на свои бывшие
    // позиции, живые записи — по позициям снимка (после удаления они
    // сдвинуты, поэтому соседом надгробия оказывается вставший рядом).
    type RowItem =
      | { kind: "ghost"; removal: HashEntryRemoval }
      | { kind: "empty" }
      | { kind: "entry"; entry: HashEntry; position: number };
    const items: RowItem[] = [];
    if (chain.length === 0 && (ghosts === undefined || ghosts.size === 0)) {
      items.push({ kind: "empty" });
    }
    for (let position = 0; position <= chain.length; position++) {
      const ghost = ghosts?.get(position);
      if (ghost !== undefined) items.push({ kind: "ghost", removal: ghost });
      if (position < chain.length) {
        items.push({ kind: "entry", entry: chain[position], position });
      }
    }

    items.forEach((item, k) => {
      if (k > 0) {
        const arrow = document.createElement("div");
        arrow.className = "arrow";
        // Стрелка к надгробию или от него: цепочка идёт мимо удалённой записи.
        if (items[k - 1].kind === "ghost" || item.kind === "ghost") {
          arrow.classList.add("skip");
        }
        row.appendChild(arrow);
      }
      if (item.kind === "ghost") {
        // Надгробие не входит в buckets: data-position — бывшая позиция
        // удалённой записи, живые номера позиций ряда оно не считает.
        const cell = document.createElement("div");
        cell.className = "hash-entry removed";
        cell.textContent = `${item.removal.key}:${item.removal.value}`;
        cell.dataset.bucket = String(i);
        cell.dataset.position = String(item.removal.position);
        row.appendChild(cell);
        return;
      }
      if (item.kind === "empty") {
        const empty = document.createElement("div");
        empty.className = "hash-entry empty";
        row.appendChild(empty);
        return;
      }
      const cell = document.createElement("div");
      cell.className = "hash-entry filled";
      cell.textContent = `${item.entry.key}:${item.entry.value}`;
      cell.dataset.bucket = String(i);
      cell.dataset.position = String(item.position);
      const role = roleByEntry.get(`${i}:${item.position}`);
      if (role !== undefined) cell.classList.add(role); // visited/added/updated/found
      row.appendChild(cell);
    });

    wrap.appendChild(row);
  }

  containerEl.replaceChildren(wrap);
}

/**
 * Ветка kind="sort": ряд ячеек всего массива (кадр самодостаточен —
 * пересоздаётся целиком, состояние не копится) с ролями подсветки:
 * "compare" — сравниваемая сейчас пара (у selection sort — обычно
 * проверяемый кандидат, а при сравнении, сменившем минимум, — прежний
 * минимум; у insertion sort — элемент префикса, сравниваемый с ключом;
 * у quicksort — текущий элемент, сравниваемый с pivot),
 * "swap" — обмениваемая, "min" — текущий минимум прохода selection sort
 * (в том числе новый минимум сразу после сравнения), "shift" — позиция,
 * в которую сейчас сдвинулось значение (insertion sort), "insert" —
 * позиция, куда вставляется ключ (insertion sort), "write" — позиция,
 * в которую сейчас записано значение при слиянии (merge sort), "pivot" —
 * позиция pivot: выбранного для partition и занимаемой финальной позиции
 * (quicksort), "boundary" — позиция границы i, конца блока строго меньших
 * значений partition (quicksort). Активные диапазоны (snap.ranges)
 * размечают ряд: у merge sort ячейки левой половины получают класс
 * in-left, правой — in-right; кадры записи диапазоны не несут (позиция
 * записи — приёмник слияния, а не половина источника), поэтому разметки
 * половин на них нет. Диапазоны partition quicksort идут без границы
 * половин (mid): их ячейки [lo, hi) получают фоновую разметку
 * in-partition, а границы шага несут роли pivot/boundary; кадр размещения
 * pivot диапазона не несёт — завершённая partition разметки не рисует.
 * Временное состояние
 * вставки insertion sort (пока ключ удерживается вне массива) рисуется
 * из полей снимка — видимое состояние задают gap и key вместе: ячейка
 * на позиции gap — пустая «дырка» (значение массива под ней — исходное
 * значение ключа до сдвигов или устаревшая копия после них — не
 * рисуется), над рядом — чип со значением удерживаемого
 * ключа (snap.key). Все сортировки
 * модуля (bubble sort и далее) идут в эту же ветку по снимку kind="sort".
 */
function renderSort(snap: SortSnapshot, containerEl: HTMLElement): void {
  const wrap = document.createElement("div");
  wrap.className = "sort";

  const caption = document.createElement("div");
  caption.className = "operation";
  caption.textContent = snap.operation === "" ? "Исходное состояние" : `Шаг: ${snap.operation}`;
  wrap.appendChild(caption);

  // Удерживаемый ключ (insertion sort): чип над рядом, пока проход ищет
  // ему место; после вставки (gap = -1) чипа нет — ключ в массиве.
  if (snap.gap >= 0) {
    const keyChip = document.createElement("div");
    keyChip.className = "sort-key";
    keyChip.textContent = `Ключ вне массива: ${snap.key}`;
    wrap.appendChild(keyChip);
  }

  const row = document.createElement("div");
  row.className = "array";
  const roleByIndex = new Map(snap.highlights.map((h) => [h.index, h.role]));
  // Активные диапазоны merge sort: левая/правая половины слияния получают
  // фоновую разметку — видно, какие части массива сейчас в работе.
  // Диапазоны без границы половин — partition quicksort: их ячейки
  // получают разметку in-partition, границы шага несут роли pivot/boundary.
  const sideByIndex = new Map<number, "in-left" | "in-right">();
  const partitionIndices = new Set<number>();
  for (const range of snap.ranges) {
    if (range.mid === undefined) {
      for (let i = range.lo; i < range.hi; i++) partitionIndices.add(i);
      continue;
    }
    for (let i = range.lo; i < range.hi; i++) {
      sideByIndex.set(i, i < range.mid ? "in-left" : "in-right");
    }
  }
  for (let i = 0; i < snap.values.length; i++) {
    const cell = document.createElement("div");
    cell.className = "cell";
    cell.dataset.index = String(i);
    if (i === snap.gap) {
      cell.classList.add("gap"); // «дырка»: значение из неё уехало, здесь ждёт ключ
    } else {
      cell.classList.add("filled");
      cell.textContent = String(snap.values[i]);
      const role = roleByIndex.get(i);
      if (role !== undefined) cell.classList.add(role); // "compare" / "swap" / "min" / "shift" / "insert" / "write"
      const side = sideByIndex.get(i);
      if (side !== undefined) cell.classList.add(side); // активные половины слияния merge sort
      if (partitionIndices.has(i)) cell.classList.add("in-partition"); // активный диапазон partition quicksort
    }
    row.appendChild(cell);
  }
  wrap.appendChild(row);

  containerEl.replaceChildren(wrap);
}
