// Пакет frame — конверт кадра визуализации (ADR-0002).
//
// Транспорт (SSE-эндпоинт) знает только про Frame и не знает про
// конкретные алгоритмы: снимок структуры данных — свой тип у каждого
// Frame Renderer, поэтому новый алгоритм не требует правок транспорта.
package frame

// KindArray — кадры со снимком массива.
const KindArray = "array"

// KindStructure — кадры со снимком линейной структуры (стек, очередь, список).
const KindStructure = "structure"

// KindHashTable — кадры со снимком хеш-таблицы (корзины с цепочками записей).
// Отдельный kind: контракт kind="structure" линейных структур не меняется.
const KindHashTable = "hash-table"

// KindSort — кадры со снимком массива всех поддерживаемых сортировок модуля.
// Отдельный kind создан, чтобы контракт kind="array" бинарного поиска не менялся.
const KindSort = "sort"

// KindTree — кадры со снимком бинарного дерева (обходы по узлам).
const KindTree = "tree"

// KindTrie — кадры со снимком префиксного дерева (Trie-сценарий).
// Отдельный kind: контракт kind="tree" бинарных деревьев не меняется.
const KindTrie = "trie"

// KindGraph — кадры со снимком графа (маршрут /api/run/graph, режимы
// dfs/bfs/cycles). Отдельный kind: контракты kind="tree" и kind="trie"
// не меняются.
const KindGraph = "graph"

// KindHeap — кадры со снимком min-кучи (маршрут /api/run/heap): внутренний
// массив и соответствующее полное бинарное дерево. Отдельный kind: контракт
// kind="tree" не меняется.
const KindHeap = "heap"

// KindDijkstra — кадры со снимком взвешенного графа и хода алгоритма
// Дейкстры (маршрут /api/run/dijkstra): топология, расстояния, предки,
// обработанные вершины, активное ребро/релаксация, запись кучи и путь.
// Отдельный kind: контракт kind="graph" не меняется.
const KindDijkstra = "dijkstra"

// KindLevenshtein — кадры со снимком расстояния Левенштейна (маршрут
// /api/run/levenshtein): source/target, DP-таблица, активная ячейка,
// кандидаты, фаза base/fill/backtrack/result, путь обратного прохода и
// итоговый edit script. Отдельный kind: остальные контракты не меняются.
const KindLevenshtein = "levenshtein"

// Frame — самодостаточный снимок визуализации на один шаг (ADR-0002).
// Клиенту не нужно накапливать состояние: кадр содержит полную картину —
// снимок структуры, подсветки и пояснение, и отрисовывается как есть.
type Frame struct {
	Step        int    `json:"step"`        // порядковый номер шага, начиная с 1
	Kind        string `json:"kind"`        // тип структуры: "array", "tree", "graph"...
	Explanation string `json:"explanation"` // текст пояснения на русском
	Data        any    `json:"data"`        // снимок структуры данных (свой тип у каждого рендерера)
}
