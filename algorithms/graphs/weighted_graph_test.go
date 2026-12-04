package graphs_test

import (
	"errors"
	"testing"

	"github.com/EvgeniiIvanov/algo/algorithms/graphs"
)

// mustNewWeighted — пустой взвешенный граф без ошибок.
func mustNewWeighted(t *testing.T, n int, directed bool) *graphs.WeightedGraph {
	t.Helper()
	g, err := graphs.NewWeighted(n, directed)
	if err != nil {
		t.Fatalf("NewWeighted(%d, %v) неожиданная ошибка: %v", n, directed, err)
	}
	return g
}

// mustWeightedEdges — взвешенный граф из списка рёбер без ошибок.
func mustWeightedEdges(t *testing.T, n int, edges []graphs.WeightedEdge, directed bool) *graphs.WeightedGraph {
	t.Helper()
	g, err := graphs.NewWeightedFromEdges(n, edges, directed)
	if err != nil {
		t.Fatalf("NewWeightedFromEdges(%d, %v) неожиданная ошибка: %v", n, edges, err)
	}
	return g
}

// mustAddWeightedEdge — добавление ребра без ошибок.
func mustAddWeightedEdge(t *testing.T, g *graphs.WeightedGraph, u, v int, w int64) {
	t.Helper()
	if err := g.AddEdge(u, v, w); err != nil {
		t.Fatalf("AddEdge(%d, %d, %d) неожиданная ошибка: %v", u, v, w, err)
	}
}

// weightedNeighbors — соседи и веса без ошибок.
func weightedNeighbors(t *testing.T, g *graphs.WeightedGraph, v int) ([]int, []int64) {
	t.Helper()
	nbrs, weights, err := g.Neighbors(v)
	if err != nil {
		t.Fatalf("Neighbors(%d) неожиданная ошибка: %v", v, err)
	}
	return nbrs, weights
}

func equalInt64s(got, want []int64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestNewWeightedEmptyAndNegativeVertices(t *testing.T) {
	for _, directed := range []bool{false, true} {
		g := mustNewWeighted(t, 0, directed)
		if got := g.N(); got != 0 {
			t.Fatalf("N() = %d, ожидалось 0", got)
		}
		if got := g.Directed(); got != directed {
			t.Fatalf("Directed() = %v, ожидалось %v", got, directed)
		}
		if _, _, err := g.Neighbors(0); !errors.Is(err, graphs.ErrVertexNotFound) {
			t.Fatalf("Neighbors(0) в пустом графе = ошибка %v, ожидалась ErrVertexNotFound", err)
		}
	}
	if _, err := graphs.NewWeighted(-1, false); !errors.Is(err, graphs.ErrNegativeNumberOfVertices) {
		t.Fatalf("NewWeighted(-1) = ошибка %v, ожидалась ErrNegativeNumberOfVertices", err)
	}
	if _, err := graphs.NewWeightedFromEdges(-1, nil, true); !errors.Is(err, graphs.ErrNegativeNumberOfVertices) {
		t.Fatalf("NewWeightedFromEdges(-1) = ошибка %v, ожидалась ErrNegativeNumberOfVertices", err)
	}
}

func TestWeightedGraphUndirectedAndDirected(t *testing.T) {
	edges := []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 5},
		{U: 1, V: 2, Weight: 0},
		{U: 2, V: 3, Weight: -4},
		{U: 0, V: 3, Weight: 7},
	}

	undirected := mustWeightedEdges(t, 5, edges, false)
	if got := undirected.N(); got != 5 {
		t.Fatalf("N() = %d, ожидалось 5", got)
	}
	if undirected.Directed() {
		t.Fatalf("Directed() = true, ожидалось false")
	}
	// Вершина 4 изолирована: это валидное состояние.
	if nbrs, weights := weightedNeighbors(t, undirected, 4); len(nbrs) != 0 || len(weights) != 0 {
		t.Fatalf("Neighbors(4) = (%v, %v), ожидались пустые списки", nbrs, weights)
	}
	for v, want := range map[int]struct {
		nbrs    []int
		weights []int64
	}{
		0: {[]int{1, 3}, []int64{5, 7}},
		1: {[]int{0, 2}, []int64{5, 0}},
		2: {[]int{1, 3}, []int64{0, -4}},
		3: {[]int{0, 2}, []int64{7, -4}},
	} {
		nbrs, weights := weightedNeighbors(t, undirected, v)
		if !equalInts(nbrs, want.nbrs) || !equalInt64s(weights, want.weights) {
			t.Fatalf("undirected Neighbors(%d) = (%v, %v), ожидалось (%v, %v)", v, nbrs, weights, want.nbrs, want.weights)
		}
	}
	// В undirected ребро проходимо в обе стороны с тем же весом.
	for _, e := range edges {
		if w, ok := undirected.Weight(e.U, e.V); !ok || w != e.Weight {
			t.Fatalf("Weight(%d, %d) = (%d, %v), ожидалось (%d, true)", e.U, e.V, w, ok, e.Weight)
		}
		if w, ok := undirected.Weight(e.V, e.U); !ok || w != e.Weight {
			t.Fatalf("Weight(%d, %d) = (%d, %v), ожидалось (%d, true)", e.V, e.U, w, ok, e.Weight)
		}
	}

	directed := mustWeightedEdges(t, 5, edges, true)
	if !directed.Directed() {
		t.Fatalf("Directed() = false, ожидалось true")
	}
	for v, want := range map[int]struct {
		nbrs    []int
		weights []int64
	}{
		0: {[]int{1, 3}, []int64{5, 7}},
		1: {[]int{2}, []int64{0}},
		2: {[]int{3}, []int64{-4}},
		3: {[]int{}, []int64{}},
		4: {[]int{}, []int64{}},
	} {
		nbrs, weights := weightedNeighbors(t, directed, v)
		if !equalInts(nbrs, want.nbrs) || !equalInt64s(weights, want.weights) {
			t.Fatalf("directed Neighbors(%d) = (%v, %v), ожидалось (%v, %v)", v, nbrs, weights, want.nbrs, want.weights)
		}
	}
	if directed.HasEdge(1, 0) {
		t.Fatalf("directed HasEdge(1, 0) = true, ожидалось false — обратного ребра нет")
	}
	if _, ok := directed.Weight(1, 0); ok {
		t.Fatalf("directed Weight(1, 0) вернул ребро, которого нет")
	}
	mustAddWeightedEdge(t, directed, 3, 0, 9)
	if w, ok := directed.Weight(3, 0); !ok || w != 9 {
		t.Fatalf("directed Weight(3, 0) = (%d, %v), ожидалось (9, true)", w, ok)
	}
}

func TestWeightedGraphDuplicateEdges(t *testing.T) {
	// В undirected (u, v) и (v, u) — одно ребро, даже при другом весе.
	g := mustWeightedEdges(t, 3, []graphs.WeightedEdge{{U: 1, V: 2, Weight: 10}}, false)
	if err := g.AddEdge(2, 1, 99); !errors.Is(err, graphs.ErrDuplicateEdge) {
		t.Fatalf("AddEdge(2, 1, 99) после AddEdge(1, 2, 10) = ошибка %v, ожидалась ErrDuplicateEdge", err)
	}
	if w, ok := g.Weight(1, 2); !ok || w != 10 {
		t.Fatalf("после отклонённого дубликата Weight(1, 2) = (%d, %v), ожидалось (10, true)", w, ok)
	}
	if w, ok := g.Weight(2, 1); !ok || w != 10 {
		t.Fatalf("после отклонённого дубликата Weight(2, 1) = (%d, %v), ожидалось (10, true)", w, ok)
	}
	if err := g.AddEdge(1, 2, 10); !errors.Is(err, graphs.ErrDuplicateEdge) {
		t.Fatalf("повторный AddEdge(1, 2, 10) = ошибка %v, ожидалась ErrDuplicateEdge", err)
	}

	// В directed повтор того же направления — дубликат, а противоположные
	// направления — разные рёбра.
	dg := mustWeightedEdges(t, 3, []graphs.WeightedEdge{{U: 1, V: 2, Weight: 10}}, true)
	if err := dg.AddEdge(1, 2, 11); !errors.Is(err, graphs.ErrDuplicateEdge) {
		t.Fatalf("повторный directed AddEdge(1, 2, 11) = ошибка %v, ожидалась ErrDuplicateEdge", err)
	}
	mustAddWeightedEdge(t, dg, 2, 1, 20)
	if w, ok := dg.Weight(2, 1); !ok || w != 20 {
		t.Fatalf("directed Weight(2, 1) = (%d, %v), ожидалось (20, true)", w, ok)
	}

	if _, err := graphs.NewWeightedFromEdges(3, []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 1},
		{U: 1, V: 0, Weight: 2},
	}, false); !errors.Is(err, graphs.ErrDuplicateEdge) {
		t.Fatalf("NewWeightedFromEdges undirected [(0,1), (1,0)] = ошибка %v, ожидалась ErrDuplicateEdge", err)
	}
	if _, err := graphs.NewWeightedFromEdges(3, []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 1},
		{U: 0, V: 1, Weight: 2},
	}, true); !errors.Is(err, graphs.ErrDuplicateEdge) {
		t.Fatalf("NewWeightedFromEdges directed [(0,1), (0,1)] = ошибка %v, ожидалась ErrDuplicateEdge", err)
	}
}

func TestWeightedGraphSelfLoop(t *testing.T) {
	for _, directed := range []bool{false, true} {
		g := mustWeightedEdges(t, 3, []graphs.WeightedEdge{{U: 2, V: 2, Weight: -3}}, directed)
		if !g.HasEdge(2, 2) {
			t.Fatalf("directed=%v: петля не сохранилась", directed)
		}
		if w, ok := g.Weight(2, 2); !ok || w != -3 {
			t.Fatalf("directed=%v: Weight(2, 2) = (%d, %v), ожидалось (-3, true)", directed, w, ok)
		}
		if deg, err := g.Degree(2); err != nil || deg != 1 {
			t.Fatalf("directed=%v: Degree(2) = (%d, %v), ожидалось (1, nil)", directed, deg, err)
		}
		nbrs, weights := weightedNeighbors(t, g, 2)
		if !equalInts(nbrs, []int{2}) || !equalInt64s(weights, []int64{-3}) {
			t.Fatalf("directed=%v: Neighbors(2) = (%v, %v), ожидалось ([2], [-3])", directed, nbrs, weights)
		}
		if err := g.AddEdge(2, 2, 0); !errors.Is(err, graphs.ErrDuplicateEdge) {
			t.Fatalf("directed=%v: повторная петля = ошибка %v, ожидалась ErrDuplicateEdge", directed, err)
		}

		// Петля и обычное ребро — две записи списка; петля учитывается один раз.
		mustAddWeightedEdge(t, g, 2, 0, 4)
		if deg, err := g.Degree(2); err != nil || deg != 2 {
			t.Fatalf("directed=%v: Degree(2) с петлёй и ребром = (%d, %v), ожидалось (2, nil)", directed, deg, err)
		}
		nbrs, weights = weightedNeighbors(t, g, 2)
		if !equalInts(nbrs, []int{0, 2}) || !equalInt64s(weights, []int64{4, -3}) {
			t.Fatalf("directed=%v: Neighbors(2) = (%v, %v), ожидалось ([0 2], [4 -3])", directed, nbrs, weights)
		}
	}
}

func TestWeightedGraphStoresZeroAndNegativeWeights(t *testing.T) {
	// Модель хранит отрицательные, нулевые и положительные веса; их
	// допустимость проверяет Дейкстра, а не конструктор графа.
	g := mustWeightedEdges(t, 4, []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 0},
		{U: 1, V: 2, Weight: -5},
		{U: 2, V: 3, Weight: 7},
	}, true)

	for _, want := range []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 0},
		{U: 1, V: 2, Weight: -5},
		{U: 2, V: 3, Weight: 7},
	} {
		if w, ok := g.Weight(want.U, want.V); !ok || w != want.Weight {
			t.Fatalf("Weight(%d, %d) = (%d, %v), ожидалось (%d, true)", want.U, want.V, w, ok, want.Weight)
		}
	}
}

func TestWeightedGraphNeighborsAscendingAndCopy(t *testing.T) {
	// Рёбра добавляются не по порядку — соседи всё равно идут по возрастанию,
	// и веса остаются при своих соседях.
	g := mustNewWeighted(t, 5, false)
	for _, e := range []graphs.WeightedEdge{
		{U: 0, V: 3, Weight: 30},
		{U: 0, V: 1, Weight: 10},
		{U: 0, V: 4, Weight: 40},
		{U: 0, V: 2, Weight: 20},
	} {
		mustAddWeightedEdge(t, g, e.U, e.V, e.Weight)
	}

	nbrs, weights := weightedNeighbors(t, g, 0)
	if !equalInts(nbrs, []int{1, 2, 3, 4}) {
		t.Fatalf("Neighbors(0) = %v, ожидалось [1 2 3 4] (по возрастанию)", nbrs)
	}
	if !equalInt64s(weights, []int64{10, 20, 30, 40}) {
		t.Fatalf("веса соседей = %v, ожидалось [10 20 30 40]", weights)
	}

	// Мутация возвращённых слайсов не меняет граф.
	nbrs[0] = 99
	weights[0] = -99
	nbrs, weights = weightedNeighbors(t, g, 0)
	if !equalInts(nbrs, []int{1, 2, 3, 4}) || !equalInt64s(weights, []int64{10, 20, 30, 40}) {
		t.Fatalf("после мутации копии Neighbors(0) = (%v, %v)", nbrs, weights)
	}
}

func TestWeightedGraphRemoveEdge(t *testing.T) {
	g := mustWeightedEdges(t, 3, []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 5},
		{U: 1, V: 1, Weight: 2},
	}, false)

	if err := g.RemoveEdge(0, 1); err != nil {
		t.Fatalf("RemoveEdge(0, 1) неожиданная ошибка: %v", err)
	}
	if g.HasEdge(0, 1) || g.HasEdge(1, 0) {
		t.Fatalf("undirected-ребро удалилось не в обе стороны")
	}
	if err := g.RemoveEdge(1, 1); err != nil {
		t.Fatalf("RemoveEdge(1, 1) неожиданная ошибка: %v", err)
	}
	if g.HasEdge(1, 1) {
		t.Fatalf("петля не удалилась")
	}
	// Удаление отсутствующего ребра — не ошибка, граф не меняется.
	if err := g.RemoveEdge(2, 2); err != nil {
		t.Fatalf("RemoveEdge(2, 2) без ребра = ошибка %v, ожидался no-op", err)
	}
	if err := g.RemoveEdge(-1, 0); !errors.Is(err, graphs.ErrVertexNotFound) {
		t.Fatalf("RemoveEdge(-1, 0) = ошибка %v, ожидалась ErrVertexNotFound", err)
	}
}

func TestWeightedGraphInvalidVertices(t *testing.T) {
	g := mustNewWeighted(t, 2, false)
	for _, c := range [][2]int{{-1, 0}, {0, 2}, {2, 0}} {
		if err := g.AddEdge(c[0], c[1], 1); !errors.Is(err, graphs.ErrVertexNotFound) {
			t.Fatalf("AddEdge(%d, %d) = ошибка %v, ожидалась ErrVertexNotFound", c[0], c[1], err)
		}
		if err := g.RemoveEdge(c[0], c[1]); !errors.Is(err, graphs.ErrVertexNotFound) {
			t.Fatalf("RemoveEdge(%d, %d) = ошибка %v, ожидалась ErrVertexNotFound", c[0], c[1], err)
		}
	}
	for _, v := range []int{-1, 2} {
		if _, _, err := g.Neighbors(v); !errors.Is(err, graphs.ErrVertexNotFound) {
			t.Fatalf("Neighbors(%d) = ошибка %v, ожидалась ErrVertexNotFound", v, err)
		}
		if _, err := g.Degree(v); !errors.Is(err, graphs.ErrVertexNotFound) {
			t.Fatalf("Degree(%d) = ошибка %v, ожидалась ErrVertexNotFound", v, err)
		}
		if g.HasEdge(0, v) {
			t.Fatalf("HasEdge(0, %d) = true, ожидалось false", v)
		}
		if _, ok := g.Weight(0, v); ok {
			t.Fatalf("Weight(0, %d) вернул ребро, которого нет", v)
		}
	}
	if _, err := graphs.NewWeightedFromEdges(3, []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 1},
		{U: 1, V: 5, Weight: 1},
	}, false); !errors.Is(err, graphs.ErrVertexNotFound) {
		t.Fatalf("NewWeightedFromEdges с ребром вне диапазона = ошибка %v, ожидалась ErrVertexNotFound", err)
	}
}
