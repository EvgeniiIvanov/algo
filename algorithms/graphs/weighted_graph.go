package graphs

import "sort"

// adjEntry — запись взвешенного списка смежности: сосед и вес ребра.
type adjEntry struct {
	to     int
	weight int64
}

// WeightedGraph — взвешенный граф на вершинах 0..n-1 в режиме directed или
// undirected. Это отдельная от невзвешенного Graph модель: список смежности
// хранит пары (сосед, вес), а веса — int64. Модель допускает отрицательные,
// нулевые и положительные веса; требование неотрицательности проверяет
// Дейкстра, а не конструктор. Петли, пустые и несвязные графы допустимы.
type WeightedGraph struct {
	n        int
	directed bool
	adj      [][]adjEntry
}

// WeightedEdge — взвешенное ребро: вершины U, V и вес Weight.
type WeightedEdge struct {
	U, V   int
	Weight int64
}

// NewWeighted создаёт взвешенный граф на n вершинах без рёбер. Пустой граф
// (n = 0) валиден; отрицательное n — ErrNegativeNumberOfVertices.
func NewWeighted(n int, directed bool) (*WeightedGraph, error) {
	if n < 0 {
		return nil, ErrNegativeNumberOfVertices
	}
	return &WeightedGraph{
		n:        n,
		directed: directed,
		adj:      make([][]adjEntry, n),
	}, nil
}

// NewWeightedFromEdges строит взвешенный граф из числа вершин и списка рёбер.
// Рёбра добавляются по одному, как AddEdge: первая ошибка (вершина вне
// диапазона или дубликат с учётом режима) отменяет построение.
func NewWeightedFromEdges(n int, edges []WeightedEdge, directed bool) (*WeightedGraph, error) {
	g, err := NewWeighted(n, directed)
	if err != nil {
		return nil, err
	}
	for _, e := range edges {
		if err := g.AddEdge(e.U, e.V, e.Weight); err != nil {
			return nil, err
		}
	}
	return g, nil
}

// N возвращает число вершин графа (вершины 0..N-1).
func (g *WeightedGraph) N() int { return g.n }

// Directed сообщает режим графа: true — ориентированный, false —
// неориентированный.
func (g *WeightedGraph) Directed() bool { return g.directed }

// Neighbors возвращает копии соседей вершины v по возрастанию номеров и их
// веса в том же порядке. Несуществующая вершина — ErrVertexNotFound.
func (g *WeightedGraph) Neighbors(v int) ([]int, []int64, error) {
	if err := g.checkVertex(v); err != nil {
		return nil, nil, err
	}
	entries := g.adj[v]
	nbrs := make([]int, len(entries))
	weights := make([]int64, len(entries))
	for i, e := range entries {
		nbrs[i] = e.to
		weights[i] = e.weight
	}
	return nbrs, weights, nil
}

func (g *WeightedGraph) checkVertex(v int) error {
	if v < 0 || v >= g.n {
		return ErrVertexNotFound
	}
	return nil
}

// AddEdge добавляет ребро u→v с весом w (в undirected — ребро {u, v}).
// Вес может быть отрицательным, нулевым или положительным. Вершина вне
// диапазона 0..n-1 — ErrVertexNotFound; ребро, которое уже есть (с учётом
// режима), — ErrDuplicateEdge независимо от веса. Петля разрешена. Соседи
// вершины u остаются в возрастающем порядке.
func (g *WeightedGraph) AddEdge(u, v int, w int64) error {
	if err := g.checkVertex(u); err != nil {
		return err
	}
	if err := g.checkVertex(v); err != nil {
		return err
	}
	if g.hasEdge(u, v) {
		return ErrDuplicateEdge
	}
	g.insertSorted(u, adjEntry{to: v, weight: w})
	if !g.directed && u != v {
		g.insertSorted(v, adjEntry{to: u, weight: w})
	}
	return nil
}

// RemoveEdge удаляет ребро u→v (в undirected — также запись v→u).
// Отсутствующее ребро — no-op без ошибки; вершина вне диапазона —
// ErrVertexNotFound.
func (g *WeightedGraph) RemoveEdge(u, v int) error {
	if err := g.checkVertex(u); err != nil {
		return err
	}
	if err := g.checkVertex(v); err != nil {
		return err
	}
	g.adj[u] = removeFirstEntry(g.adj[u], v)
	if !g.directed && u != v {
		g.adj[v] = removeFirstEntry(g.adj[v], u)
	}
	return nil
}

// HasEdge сообщает, есть ли ребро u→v; для несуществующей вершины — false
// (предикат: без ошибки и без паники).
func (g *WeightedGraph) HasEdge(u, v int) bool {
	if err := g.checkVertex(u); err != nil {
		return false
	}
	if err := g.checkVertex(v); err != nil {
		return false
	}
	return g.hasEdge(u, v)
}

// Weight возвращает вес ребра u→v и true, если ребро есть. Для
// отсутствующего ребра или несуществующей вершины — (0, false).
func (g *WeightedGraph) Weight(u, v int) (int64, bool) {
	if err := g.checkVertex(u); err != nil {
		return 0, false
	}
	if err := g.checkVertex(v); err != nil {
		return 0, false
	}
	s := g.adj[u]
	i := sort.Search(len(s), func(k int) bool { return s[k].to >= v })
	if i < len(s) && s[i].to == v {
		return s[i].weight, true
	}
	return 0, false
}

// Degree возвращает длину списка смежности вершины v (петля учитывается
// один раз); несуществующая вершина — ErrVertexNotFound.
func (g *WeightedGraph) Degree(v int) (int, error) {
	if err := g.checkVertex(v); err != nil {
		return 0, err
	}
	return len(g.adj[v]), nil
}

// hasEdge проверяет наличие ребра u→v бинарным поиском в упорядоченном
// списке соседей вершины u.
func (g *WeightedGraph) hasEdge(u, v int) bool {
	s := g.adj[u]
	i := sort.Search(len(s), func(k int) bool { return s[k].to >= v })
	return i < len(s) && s[i].to == v
}

// insertSorted вставляет запись e в список соседей вершины u с сохранением
// возрастающего порядка по номеру соседа. Предусловие: ребра u→e.to ещё
// нет — публичные дубликаты отклоняет AddEdge проверкой hasEdge до вставки.
func (g *WeightedGraph) insertSorted(u int, e adjEntry) {
	s := g.adj[u]
	i := sort.Search(len(s), func(k int) bool { return s[k].to >= e.to })
	if i < len(s) && s[i].to == e.to {
		return
	}
	s = append(s, adjEntry{})
	copy(s[i+1:], s[i:])
	s[i] = e
	g.adj[u] = s
}

// removeFirstEntry удаляет из слайса первую запись с соседом x и возвращает
// укороченный слайс; отсутствующая запись — тот же слайс.
func removeFirstEntry(s []adjEntry, x int) []adjEntry {
	for i, e := range s {
		if e.to == x {
			return append(s[:i], s[i+1:]...)
		}
	}
	return s
}
