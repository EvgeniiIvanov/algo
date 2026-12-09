// Типы кадров — зеркало visual/frame.Frame на стороне бэкенда.
// Источник истины: visual/frame/frame.go (ADR-0002). Меняется вместе с ним.

/** Известные `kind` кадров. Другие принимаем как `unknown`, не падаем. */
export const KIND_ARRAY = "array" as const;
export const KIND_STRUCTURE = "structure" as const;
export const KIND_HASH_TABLE = "hash-table" as const;
export const KIND_SORT = "sort" as const;
export const KIND_TREE = "tree" as const;
export const KIND_TRIE = "trie" as const;
export const KIND_GRAPH = "graph" as const;
export const KIND_HEAP = "heap" as const;
export const KIND_DIJKSTRA = "dijkstra" as const;
export const KIND_LEVENSHTEIN = "levenshtein" as const;
export type ArrayKind = typeof KIND_ARRAY;
export type StructureKind = typeof KIND_STRUCTURE;
export type HashTableKind = typeof KIND_HASH_TABLE;
export type SortKind = typeof KIND_SORT;
export type TreeKind = typeof KIND_TREE;
export type TrieKind = typeof KIND_TRIE;
export type GraphKind = typeof KIND_GRAPH;
export type HeapKind = typeof KIND_HEAP;
export type DijkstraKind = typeof KIND_DIJKSTRA;
export type LevenshteinKind = typeof KIND_LEVENSHTEIN;
export type Kind =
  | ArrayKind
  | StructureKind
  | HashTableKind
  | SortKind
  | TreeKind
  | TrieKind
  | GraphKind
  | HeapKind
  | DijkstraKind
  | LevenshteinKind
  | (string & { readonly __brand?: unique symbol });

/** Снимок массива — `Data` кадра для бинарного поиска. */
export interface ArraySnapshot {
  values: number[];
  low: number;
  high: number;
  /** -1 — на этом шаге нет сравниваемой середины. */
  mid: number;
  /** -1 — значение ещё не найдено / не найдено вообще. */
  foundIndex: number;
}

/**
 * Подсветка одной позиции с ролью — что с ней случилось на шаге.
 * Роли: "added" (ячейка записана) / "removed" (ячейка освобождена) /
 * "shifted" (значение сдвинулось из соседней ячейки) /
 * "visited" (узел посещён обходом — односвязный список) /
 * "relinked" (связь next узла переключена — односвязный список) /
 * "found" (узел с искомым значением найден).
 */
export interface StructureHighlight {
  index: number;
  /**
   * Роль: "added" (узел/ячейка добавлены) / "removed" (узел/ячейка
   * освобождены) / "shifted" (значение сдвинулось из соседней ячейки) /
   * "visited" (узел посещён обходом — односвязный список) /
   * "relinked" (связь next узла переключена — односвязный список) /
   * "found" (узел с искомым значением найден — односвязный список).
   */
  role: string;
}

/**
 * Снимок линейной структуры — `Data` кадра kind="structure"
 * (зеркало render.StructureSnapshot). Один снимок на все структуры модуля;
 * переключение рендера — по полю structure.
 */
export interface StructureSnapshot {
  /** Идентичность структуры: "stack" / "queue" / "list" / "linked-list". */
  structure: string;
  /**
   * Сколько ячеек рисовать: у фиксированных структур (stack/queue) — заданная
   * ёмкость, весь ряд с пустыми ячейками; у растущего списка — текущее число
   * заполненных ячеек (совпадает с values.length, 0 — пустой список).
   */
  capacity: number;
  /** Содержимое в логическом порядке (стек: дно → вершина, очередь и список: голова → хвост). */
  values: number[];
  /** Подсветки затронутых позиций с ролью. */
  highlights: StructureHighlight[];
  /** Указатель top — индекс вершины стека; -1 — пуста или это очередь. */
  top: number;
  /**
   * Указатель head — индекс головы очереди; у односвязного списка — узел 0.
   * -1 — пуста или это стек.
   */
  head?: number;
  /** Указатель tail — индекс хвоста очереди/списка; -1 — пуста или это стек. */
  tail?: number;
  /** Имя операции шага ("push 5", "enqueue 3", "pop"); пусто — стартовый кадр. */
  operation: string;
}

/**
 * Подсветка одной записи цепочки хеш-таблицы с ролью — что с ней случилось
 * на шаге кадра kind="hash-table". Роли: "visited" (запись посещена обходом
 * цепочки) / "added" (запись вставлена во главу цепочки) /
 * "updated" (значение существующего ключа переписано) /
 * "found" (запись с искомым ключом найдена). Удалённая запись в подсветках
 * не участвует: в снимке её уже нет — она несётся надгробием в `removed`
 * (см. HashEntryRemoval), иначе роль указывала бы на соседа, вставшего
 * на её место.
 */
export interface HashEntryHighlight {
  /** Корзина, в которой лежит запись. */
  bucket: number;
  /** Позиция записи в цепочке (0 — голова цепочки). */
  position: number;
  role: string;
}

/**
 * Запись, удалённая на этом шаге: надгробие на бывшей позиции цепочки.
 * Живые записи снимка (buckets) её уже не содержат — надгробие несёт ключ
 * и значение, чтобы учащийся видел, что именно удалилось и где стояло;
 * renderer рисует его между соседями по бывшей позиции.
 */
export interface HashEntryRemoval {
  /** Корзина, из которой удалили запись. */
  bucket: number;
  /** Бывшая позиция записи в цепочке (0 — голова). */
  position: number;
  /** Ключ удалённой записи. */
  key: number;
  /** Удалённое значение. */
  value: number;
}

/** Одна запись цепочки корзины хеш-таблицы. */
export interface HashEntry {
  key: number;
  value: number;
}

/**
 * Снимок хеш-таблицы — `Data` кадра kind="hash-table" (зеркало
 * render.HashTableSnapshot). Самодостаточен (ADR-0002): все корзины
 * с их цепочками идут в каждом кадре — от головы записи.
 */
export interface HashTableSnapshot {
  /** Число корзин, заданное при создании таблицы. */
  bucketCount: number;
  /** Содержимое каждой корзины: цепочка записей от головы. */
  buckets: HashEntry[][];
  /** Корзина, выбранная хешированием на шаге; -1 — шаг без выбора. */
  highlightBucket: number;
  /** Подсветки затронутых живых записей с ролью. */
  highlights: HashEntryHighlight[];
  /** Надгробия шага: удалённые записи на бывших позициях; пустой массив — шагов удаления нет. */
  removed: HashEntryRemoval[];
  /** Число записей во всей таблице. */
  entryCount: number;
  /** Имя операции шага ("put 6 20", "get 9"); пусто — стартовый кадр. */
  operation: string;
}

/**
 * Подсветка одной позиции массива сортировки с ролью — что с ней случилось
 * на шаге кадра kind="sort". Роли: "compare" (позиция сравниваемой сейчас
 * пары; у selection sort — обычно проверяемый кандидат, а при сравнении,
 * сменившем минимум, — прежний минимум; у insertion sort — элемент
 * отсортированного префикса, сравниваемый с ключом; у merge sort — голова
 * одной из сравниваемых половин; у quicksort — текущий элемент,
 * сравниваемый с pivot) / "swap" (позиция обмениваемой сейчас
 * пары) / "min" (текущий минимум прохода selection sort — в том числе
 * новый минимум сразу после сравнения) / "shift" (позиция, в которую
 * сейчас сдвинулось значение — приёмник сдвига; источник становится
 * «дыркой» и помечается полем gap, не ролью, insertion sort) / "insert"
 * (позиция, куда вставляется ключ — insertion sort) / "write" (позиция,
 * в которую сейчас записано значение при слиянии — merge sort) /
 * "pivot" (позиция pivot: выбранного для partition и занимаемой финальной
 * позиции — quicksort) / "boundary" (позиция границы i: конец блока
 * строго меньших значений в partition — quicksort).
 */
export interface SortHighlight {
  index: number;
  role: string;
}

/**
 * Активный диапазон шага сортировки: [lo, hi) сейчас используется
 * алгоритмом. Merge sort несёт mid — границу половин слияния; quicksort
 * несёт диапазон partition [lo, hi) без mid (у partition нет границы
 * половин). Другие сортировки диапазонов не несут.
 */
export interface SortRange {
  lo: number;
  /** Граница половин слияния: левая часть [lo, mid), правая [mid, hi) — только merge sort. */
  mid?: number;
  hi: number;
}

/**
 * Снимок массива сортировки — `Data` кадра kind="sort" (зеркало
 * render.SortSnapshot). Самодостаточен (ADR-0002): весь массив идёт
 * в каждом кадре, клиент ничего не докапливает.
 */
export interface SortSnapshot {
  /**
   * Весь массив на шаге (копия бэкенда). При gap >= 0 значение
   * values[gap] — исходное значение ключа до сдвигов, а после сдвигов —
   * устаревшая копия сдвинутого значения: в обоих случаях рендер его
   * скрывает; видимое состояние вставки задают gap и key вместе,
   * а не values в одиночку.
   */
  values: number[];
  /** Подсветки сравниваемых/обмениваемых/сдвигаемых позиций, минимума и вставки. */
  highlights: SortHighlight[];
  /** Имя шага ("сравнение 0 1", "обмен 1 2", "сдвиг 0 → 1"); пусто — стартовый кадр. */
  operation: string;
  /**
   * Индекс «дырки» — пустой позиции, ожидающей удерживаемый ключ
   * (insertion sort, пока ключ вне массива); -1 — дырки на шаге нет
   * (стартовый кадр, bubble/selection, шаг после вставки).
   */
  gap: number;
  /**
   * Значение удерживаемого ключа (insertion sort); осмыслен только
   * при gap >= 0, иначе 0 и рендером игнорируется.
   */
  key: number;
  /**
   * Активные диапазоны шага (merge sort: сливаемый отрезок [lo, hi)
   * с границей половин mid; quicksort: partition [lo, hi) без mid);
   * у других сортировок — пустой массив.
   * Поле обратно совместимо: старые снимки без ranges читаются как [].
   */
  ranges: SortRange[];
}

/**
 * Снимок бинарного дерева — `Data` кадра kind="tree" (зеркало
 * render.TreeSnapshot). Самодостаточен (ADR-0002): полная топология узлов
 * в каждом кадре, преподаваемое состояние — активный узел и посещённая
 * последовательность. Идентификаторы — путь узла от корня
 * (["root", "L", "LR"...]), не зависят от значения: узлы с одинаковыми
 * значениями различимы.
 */
export interface TreeSnapshot {
  /**
   * Порядок обхода: "in-order" / "pre-order" / "post-order" / "level-order".
   * У кадров сценария BST значение "bst" — не порядок обхода, а маркер
   * семейства кадров BST: visited и queue в таких кадрах всегда пустые.
   */
  order: string;
  /** Все узлы дерева: полный снимок топологии (пустой массив — пустое дерево). */
  nodes: TreeNodeData[];
  /** Идентификатор корня; "" — пустое дерево. */
  rootId: string;
  /** Посещаемый узел шага; "" — стартовый кадр. */
  activeId: string;
  /** Уже посещённые узлы с порядковыми номерами, с 1. */
  visited: TreeVisit[];
  /**
   * FIFO-очередь обхода по уровням: идентификаторы узлов от головы
   * к хвосту ([] — очередь опустела; у DFS-порядков всегда []).
   * Обратно совместимо: старые снимки без queue читаются как [].
   */
  queue: string[];
  /** Имя шага ("старт", "посещение LR"); пусто — стартовый кадр. */
  operation: string;
}

/** Один узел дерева в снимке: значение и связи соседей по ID ("" — потомка нет). */
export interface TreeNodeData {
  id: string;
  value: number;
  leftId: string;
  rightId: string;
}

/** Уже посещённый узел с его номером в порядке обхода (с 1). */
export interface TreeVisit {
  id: string;
  position: number;
}

/**
 * Состояния ребра в edgeCheck — закрытое множество (зеркало render):
 * единый источник и для типа, и для runtime-валидации рендера.
 */
export const TRIE_EDGE_STATES = ["reused", "created", "missing"] as const;

/** Состояние ребра библиотечного события Trie. */
export type TrieEdgeState = (typeof TRIE_EDGE_STATES)[number];

/**
 * Закрытое множество значений result (зеркало render.TrieResult) — единый
 * источник для типа и runtime-валидации: insert / already-existed,
 * found / not-found, prefix-found / prefix-not-found, deleted /
 * not-deleted.
 */
export const TRIE_RESULT_VALUES = [
  "insert",
  "already-existed",
  "found",
  "not-found",
  "prefix-found",
  "prefix-not-found",
  "deleted",
  "not-deleted",
] as const;

/** Итог команды в кадре результата операции Trie. */
export type TrieResultValue = (typeof TRIE_RESULT_VALUES)[number];

/**
 * Проверка ребра по руне в кадре посещения/проверки снимка Trie —
 * зеркало render.TrieEdgeCheck. Rune — JSON-строка ровно из одной руны
 * (Unicode scalar value, не числовой код); State — состояние ребра
 * библиотечного события: "reused" / "created" / "missing".
 */
export interface TrieEdgeCheck {
  rune: string;
  state: TrieEdgeState;
}

/**
 * Один узел Trie в снимке: идентификатор (frame-local путь от корня
 * по rune-меткам рёбер, например "root/U+043F/U+0440"), отметка конца
 * слова и идентификаторы потомков в каноническом порядке снимка
 * (по возрастанию кода руны).
 */
export interface TrieNodeData {
  id: string;
  isEnd: boolean;
  children: string[];
}

/**
 * Снимок Trie — `Data` кадра kind="trie" (зеркало render.TrieSnapshot).
 * Самодостаточен (ADR-0002): полная топология с произвольным ветвлением
 * копируется в каждый кадр. ActivePath — активный путь текущего шага от
 * корня (только существующие узлы: при missing — до родителя отсутствующего
 * ребра); в стартовом, pruning-кадрах и кадре результата операции — [].
 * EdgeCheck не null только в кадре посещения/проверки руны; Result не null
 * только в кадре результата операции.
 */
export interface TrieSnapshot {
  /** Все узлы снимка, корень первым (корень-заглушка есть и в пустом Trie). */
  nodes: TrieNodeData[];
  /** Идентификатор корня: всегда "root". */
  rootId: string;
  /** Активный путь шага: идентификаторы от корня; [] — пути нет. */
  activePath: string[];
  /** Проверка ребра шага; null — шаг без проверки ребра. */
  edgeCheck: TrieEdgeCheck | null;
  /** Итог команды; null до кадра результата операции. */
  result: TrieResultValue | null;
  /** Имя операции шага ("insert кот"); пусто — стартовый кадр. */
  operation: string;
}

/**
 * Состояния проверки ребра в кадре графа — закрытое множество (зеркало
 * render.GraphEdge*): "discover" — сосед не посещён (dfs/cycles — рекурсивный
 * спуск, bfs — постановка в очередь следующим событием); "skip" — сосед
 * уже посещён/завершён и циклом ребро не является; "cycle" — ребро цикличное
 * (directed — обратное ребро в серую вершину, undirected — ребро к посещённой
 * вершине, не являющейся родителем); "parent" — undirected: ребро к родителю
 * в дереве обхода, не цикл.
 */
export const GRAPH_EDGE_STATES = ["discover", "skip", "cycle", "parent"] as const;

/** Состояние проверки ребра библиотечного события обхода (DFS/BFS/cycles). */
export type GraphEdgeState = (typeof GRAPH_EDGE_STATES)[number];

/**
 * Раскраска вершин режима cycles — закрытое множество (зеркало render):
 * "white" — не посещена; "gray" — directed: на текущем пути рекурсии;
 * "black" — directed: завершена; undirected: посещена.
 * "unknown" — диагностический sentinel, а не рабочее состояние: сервер
 * отдаёт его, если алгоритм прислал цвет вне white/gray/black. Нормальный
 * алгоритм выдаёт только три первых цвета; unknown принимается, чтобы
 * ошибку было видно в кадре, а не прятать её под валидным цветом.
 */
export const GRAPH_VERTEX_COLORS = ["white", "gray", "black", "unknown"] as const;

/** Цвет вершины в режиме cycles. */
export type GraphVertexColor = (typeof GRAPH_VERTEX_COLORS)[number];

/** Одна вершина графа в снимке: идентификатор 0..n-1 и позиция на единичной окружности. */
export interface GraphVertexData {
  id: number;
  x: number;
  y: number;
}

/** Одно ребро графа в снимке: пара вершин в направлении ввода. */
export interface GraphEdgeData {
  from: number;
  to: number;
}

/** Уже посещённая вершина графа с её номером в порядке обхода (с 1). */
export interface GraphVisit {
  vertex: number;
  position: number;
}

/** Проверяемое ребро шага обхода: движение from→to и его исход. */
export interface GraphEdgeCheck {
  from: number;
  to: number;
  state: GraphEdgeState;
}

  /**
   * Снимок графа — `Data` кадра kind="graph" (зеркало render.GraphSnapshot).
   * Самодостаточен (ADR-0002): вся топология (вершины 0..n-1, рёбра в
   * направлении ввода, флаг directed) и оба представления (список и матрица
   * смежности) копируются в каждый кадр; позиции вершин детерминированы —
   * круговая раскладка на единичной окружности (вершина 0 наверху, по часовой
   * стрелке). Преподаваемое состояние: активная вершина (-1 — стартовый кадр),
   * состояние режима (dfs — путь рекурсии; bfs — очередь, расстояния и
   * восстановленный кратчайший путь в поле path; cycles — раскраска вершин и
   * свидетель), посещённые вершины с порядком и проверяемое ребро (null — шаг
   * без проверки ребра). Старт (-1 в cycles) и итог (result) — контракт
   * режима cycles.
   */
export interface GraphSnapshot {
  /** Режим маршрута: "dfs", "bfs" или "cycles". */
  mode: string;
  /** Ориентированный ли граф. */
  directed: boolean;
  /** Стартовая вершина; -1 — режим cycles (пользовательского старта нет). */
  start: number;
  /** Целевая вершина bfs; -1 — цели нет (в том числе весь dfs/cycles). */
  target: number;
  /** Все вершины с круговой раскладкой (пустой граф — []). */
  vertices: GraphVertexData[];
  /** Рёбра в направлении ввода (без рёбер — []). */
  edges: GraphEdgeData[];
  /** Список смежности: соседи по возрастанию номеров; длина — число вершин. */
  adjacencyList: number[][];
  /** Матрица смежности V×V из нулей и единиц. */
  matrix: number[][];
  /** Активная вершина шага; -1 — стартовый кадр. */
  active: number;
  /** Путь режима: рекурсии в dfs/cycles, восстановленный кратчайший путь в bfs ([] — пути нет). */
  path: number[];
  /** Очередь BFS в порядке FIFO; в dfs/cycles — []. */
  queue: number[];
  /** Расстояния BFS по вершинам (-1 — не достигнута); в dfs/cycles — []. */
  dist: number[];
  /** Посещённые вершины с порядковыми номерами, с 1. */
  visited: GraphVisit[];
  /** Ребро шага; null — шаг без проверки ребра. */
  edgeCheck: GraphEdgeCheck | null;
  /** Раскраска вершин режима cycles: белый/серый/чёрный; вне cycles — []. */
  colors: GraphVertexColor[];
  /** Найденное цикличное ребро в ориентации проверки; null — цикла нет/вне cycles. */
  witness: GraphEdgeData | null;
  /** Имя шага ("вход в 0", "ребро 0→1"); пусто — стартовый кадр. */
  operation: string;
  /** Итог Run (bfs: путь/«пути нет»; cycles: найденный цикл/«циклов нет»); пусто — у шага нет итога. */
  result: string;
}

/**
 * Пара (priority, value) элемента min-кучи: priority задаёт порядок
 * извлечения, при равном priority раньше идёт меньший value.
 */
export interface HeapPair {
  priority: number;
  value: number;
}

/** Элемент внутреннего массива кучи: индекс и пара. */
export interface HeapItemData extends HeapPair {
  /** Индекс во внутреннем массиве (совпадает с порядком элементов). */
  index: number;
}

/**
 * Узел полного бинарного дерева, соответствующего массиву кучи. Связи
 * заданы индексами: parent (-1 у корня), left/right (-1 — потомка нет);
 * depth — уровень узла (корень 0). Поля дублируют пару массива, чтобы
 * renderer не пересчитывал топологию.
 */
export interface HeapNodeData extends HeapPair {
  index: number;
  parent: number;
  left: number;
  right: number;
  depth: number;
}

/** Фазы операции шага — закрытое множество (пустая строка — исходный кадр). */
export const HEAP_PHASES = ["", "push", "sift-up", "sift-down", "pop"] as const;
export type HeapPhase = (typeof HEAP_PHASES)[number];

/** Сравниваемая пара шага: позиции и значения до возможного обмена. */
export interface HeapCompareData {
  a: number;
  b: number;
  itemA: HeapPair;
  itemB: HeapPair;
  /** less(itemA, itemB): true — элемент A меньше элемента B. */
  less: boolean;
}

/** Фактический обмен шага: позиции и значения до обмена. */
export interface HeapSwapData {
  a: number;
  b: number;
  itemA: HeapPair;
  itemB: HeapPair;
}

/**
 * Снимок min-кучи — `Data` кадра kind="heap" (зеркало render.HeapSnapshot).
 * Самодостаточен (ADR-0002): внутренний массив и полное бинарное дерево
 * копируются в каждый кадр; активный индекс, фаза, сравниваемая пара,
 * обмен и извлечённый минимум несут состояние шага.
 */
export interface HeapSnapshot {
  /** Внутренний массив: индекс, priority и value каждого элемента. */
  items: HeapItemData[];
  /** Полное бинарное дерево массива с индексами и связями родитель/потомки. */
  tree: HeapNodeData[];
  /** Активный индекс шага; -1 — активного элемента нет. */
  active: number;
  /** "push" / "sift-up" / "sift-down" / "pop"; "" — исходный кадр. */
  phase: HeapPhase;
  /** Сравниваемая пара шага; null — шаг без сравнения. */
  compare: HeapCompareData | null;
  /** Фактический обмен шага; null — шаг без обмена. */
  swap: HeapSwapData | null;
  /** Извлечённый минимум; null — шаг без извлечения. */
  extracted: HeapPair | null;
  /** Имя операции шага; пусто — исходный кадр. */
  operation: string;
}

/** Одна вершина взвешенного графа: идентификатор и позиция на единичной окружности. */
export interface DijkstraVertexData {
  id: number;
  x: number;
  y: number;
}

/** Одно взвешенное ребро снимка в направлении ввода. */
export interface DijkstraEdgeData {
  from: number;
  to: number;
  weight: number;
}

/** Запись взвешенного списка смежности: сосед и вес ребра. */
export interface DijkstraAdjEntry {
  vertex: number;
  weight: number;
}

/** Запись очереди приоритетов: расстояние и вершина. */
export interface DijkstraHeapEntry {
  distance: number;
  vertex: number;
}

/** Запись кучи шага: актуальная или устаревшая (stale). */
export interface DijkstraEntryData extends DijkstraHeapEntry {
  stale: boolean;
}

/** Проверяемое ребро шага и исход релаксации. */
export interface DijkstraEdgeCheck {
  from: number;
  to: number;
  weight: number;
  candidate: number;
  relaxed: boolean;
}

/**
 * Снимок Дейкстры — `Data` кадра kind="dijkstra" (зеркало
 * render.DijkstraSnapshot). Самодостаточен (ADR-0002): взвешенная топология,
 * список смежности и состояние шага копируются в каждый кадр.
 */
export interface DijkstraSnapshot {
  directed: boolean;
  start: number;
  /** Цель; -1 — не задана. */
  target: number;
  vertices: DijkstraVertexData[];
  edges: DijkstraEdgeData[];
  adjacencyList: DijkstraAdjEntry[][];
  /** Расстояния (-1 — не достигнута). */
  dist: number[];
  /** Предки (-1 — нет). */
  prev: number[];
  /** Порядок обработки вершин. */
  processed: number[];
  /** Активная вершина; -1 — нет. */
  active: number;
  /** Активное ребро/релаксация; null — шаг без ребра. */
  edgeCheck: DijkstraEdgeCheck | null;
  /** Запись кучи шага; null — шаг без записи. */
  entry: DijkstraEntryData | null;
  /** Очередь приоритетов как массив пар (distance, vertex). */
  heap: DijkstraHeapEntry[];
  /** Путь до цели; пусто — пути нет/цели нет. */
  path: number[];
  operation: string;
  result: string;
}

/** Фазы кадра kind="levenshtein". */
export const LEVENSHTEIN_PHASES = ["base", "fill", "backtrack", "result"] as const;
export type LevenshteinPhase = (typeof LEVENSHTEIN_PHASES)[number];

/** Ячейка DP-таблицы: значение и признак вычисленности. */
export interface LevenshteinCell {
  /** Значение ячейки; у невычисленной — 0. */
  value: number;
  /** Вычислена ли ячейка (false — ячейка ещё неизвестна). */
  known: boolean;
}

/** Координаты ячейки таблицы: i — префикс source, j — префикс target. */
export interface LevenshteinCellRef {
  i: number;
  j: number;
}

/** Три кандидата внутренней ячейки и операция диагонали. */
export interface LevenshteinCandidates {
  delete: number;
  insert: number;
  diag: number;
  /** "match" или "replace". */
  diagOp: string;
}

/** Один переход обратного прохода: из (i, j) в (nextI, nextJ). */
export interface LevenshteinPathStep extends LevenshteinCellRef {
  op: string;
  /** Rune исходной строки; пусто — операция её не использует. */
  a: string;
  /** Rune целевой строки; пусто — операция её не использует. */
  b: string;
  nextI: number;
  nextJ: number;
}

/** Одна операция итогового edit script в прямом порядке преобразования. */
export interface LevenshteinScriptStep {
  op: string;
  a: string;
  b: string;
}

/**
 * Снимок Левенштейна — `Data` кадра kind="levenshtein" (зеркало
 * render.LevenshteinSnapshot). Самодостаточен (ADR-0002): source/target и
 * полная таблица копируются в каждый кадр, состояние шага — фаза, активная
 * ячейка, кандидаты, путь и итог.
 */
export interface LevenshteinSnapshot {
  /** Rune исходной строки: каждая rune — строка из одного символа. */
  source: string[];
  /** Rune целевой строки: каждая rune — строка из одного символа. */
  target: string[];
  /** Таблица (source.length+1) × (target.length+1). */
  table: LevenshteinCell[][];
  phase: LevenshteinPhase;
  /** Активная ячейка; null — шаг без ячейки. */
  active: LevenshteinCellRef | null;
  /** Кандидаты шага; null — шаг не вычисляет внутреннюю ячейку. */
  candidates: LevenshteinCandidates | null;
  /** Выбранная операция шага; пусто — операции нет. */
  chosen: string;
  /** Переходы обратного прохода в порядке (m,n) → (0,0). */
  path: LevenshteinPathStep[];
  /** Расстояние; -1 — ещё не вычислено. */
  distance: number;
  /** Итоговый edit script; пусто до кадра result. */
  script: LevenshteinScriptStep[];
}

/** Кадр визуализации. Самодостаточен (ADR-0002). */
export interface Frame {
  /** Порядковый номер шага, начиная с 1. */
  step: number;
  kind: Kind;
  /** Пояснение на русском. */
  explanation: string;
  /** Снимок структуры. У каждого рендерера свой тип. */
  data:
    | ArraySnapshot
    | StructureSnapshot
    | HashTableSnapshot
    | SortSnapshot
    | TreeSnapshot
    | TrieSnapshot
    | GraphSnapshot
    | HeapSnapshot
    | DijkstraSnapshot
    | LevenshteinSnapshot
    | { readonly [key: string]: unknown };
}
