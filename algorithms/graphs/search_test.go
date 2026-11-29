package graphs_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/EvgeniiIvanov/algo/algorithms/graphs"
)

// emitSpy — эмиттер-шпион: собирает события для проверок последовательности.
type emitSpy struct {
	events []graphs.DFSEvent
}

func (s *emitSpy) Emit(ev graphs.DFSEvent) {
	s.events = append(s.events, ev)
}

// mustDFS — тихий режим: порядок посещения без ошибок.
func mustDFS(t *testing.T, g *graphs.Graph, start int) []int {
	t.Helper()

	order, err := g.DFS(start, nil)
	if err != nil {
		t.Fatalf("DFS(%d) неожиданная ошибка: %v", start, err)
	}
	return order
}

// mustEdges — конструктор графа из рёбер без ошибок.
func mustEdges(t *testing.T, n int, edges []graphs.Edge, directed bool) *graphs.Graph {
	t.Helper()

	g, err := graphs.NewFromEdges(n, edges, directed)
	if err != nil {
		t.Fatalf("NewFromEdges(%d, %v, %v) неожиданная ошибка: %v", n, edges, directed, err)
	}
	return g
}

// TestDFSQuietConnected — связный undirected-граф: соседи перебираются
// по возрастанию номеров, порядок посещения — фактический порядок обхода
// «в глубину», а не сортировка по возрастанию.
func TestDFSQuietConnected(t *testing.T) {
	// 0: [1, 2], 1: [0, 3], 2: [0, 3], 3: [1, 2]
	g := mustEdges(t, 4, []graphs.Edge{{U: 0, V: 1}, {U: 0, V: 2}, {U: 1, V: 3}, {U: 2, V: 3}}, false)

	// В глубину: 0 → 1 → 3 → 2; вершина 2 посещается четвёртой, хотя её
	// номер меньше тройки.
	if got, want := mustDFS(t, g, 0), []int{0, 1, 3, 2}; !equalInts(got, want) {
		t.Fatalf("DFS(0) = %v, ожидалось %v", got, want)
	}
	// Старт с другой вершины — другая последовательность с теми же правилами.
	if got, want := mustDFS(t, g, 2), []int{2, 0, 1, 3}; !equalInts(got, want) {
		t.Fatalf("DFS(2) = %v, ожидалось %v", got, want)
	}
}

// TestDFSQuietDisconnectedAndIsolated — несвязный граф и изолированная
// стартовая вершина: недостижимые вершины не входят в порядок.
func TestDFSQuietDisconnectedAndIsolated(t *testing.T) {
	// Компоненты {0, 1} и {3, 4}, вершина 2 изолирована.
	g := mustEdges(t, 5, []graphs.Edge{{U: 0, V: 1}, {U: 3, V: 4}}, false)

	if got, want := mustDFS(t, g, 0), []int{0, 1}; !equalInts(got, want) {
		t.Fatalf("DFS(0) = %v, ожидалось %v — чужая компонента не обходится", got, want)
	}
	if got, want := mustDFS(t, g, 3), []int{3, 4}; !equalInts(got, want) {
		t.Fatalf("DFS(3) = %v, ожидалось %v", got, want)
	}
	// Старт из вершины без рёбер: единственное посещение — сама вершина.
	if got, want := mustDFS(t, g, 2), []int{2}; !equalInts(got, want) {
		t.Fatalf("DFS(2) = %v, ожидалось %v", got, want)
	}
}

// TestDFSQuietDirected — directed-граф: движение только по стрелкам,
// обратные рёбра недостижимую вершину не делают достижимой.
func TestDFSQuietDirected(t *testing.T) {
	// 0→1, 0→2, 2→0: вершина 1 не имеет обратных рёбер, 3 вообще изолирована.
	g := mustEdges(t, 4, []graphs.Edge{{U: 0, V: 1}, {U: 0, V: 2}, {U: 2, V: 0}}, true)

	if got, want := mustDFS(t, g, 0), []int{0, 1, 2}; !equalInts(got, want) {
		t.Fatalf("DFS(0) = %v, ожидалось %v", got, want)
	}
	// Из 1 нет исходящих рёбер — достижима только она сама; вершина 0
	// из вершины 1 недостижима, хотя 0→1 существует.
	if got, want := mustDFS(t, g, 1), []int{1}; !equalInts(got, want) {
		t.Fatalf("DFS(1) = %v, ожидалось %v", got, want)
	}
}

// TestDFSLoop — петля: одно событие ребра, повторного входа нет, обход
// завершается.
func TestDFSLoop(t *testing.T) {
	g := mustEdges(t, 2, []graphs.Edge{{U: 0, V: 0}, {U: 0, V: 1}}, true)

	if got, want := mustDFS(t, g, 0), []int{0, 1}; !equalInts(got, want) {
		t.Fatalf("DFS(0) = %v, ожидалось %v", got, want)
	}

	spy := &emitSpy{}
	if _, err := g.DFS(0, spy); err != nil {
		t.Fatalf("DFS(0) с эмиттером неожиданная ошибка: %v", err)
	}
	loops := 0
	for _, ev := range spy.events {
		if ev.Kind == graphs.DFSEdge && ev.V == 0 && ev.U == 0 {
			loops++
		}
	}
	if loops != 1 {
		t.Fatalf("петля 0→0 дала %d событий ребра, ожидалось 1", loops)
	}
}

// TestDFSQuietMatchesEmitter — тихий режим и режим с эмиттером дают один
// и тот же результат (ADR-0001: одно и то же выполнение).
func TestDFSQuietMatchesEmitter(t *testing.T) {
	for _, directed := range []bool{false, true} {
		g := mustEdges(t, 5, []graphs.Edge{{U: 0, V: 1}, {U: 1, V: 2}, {U: 3, V: 4}}, directed)
		for start := 0; start < 5; start++ {
			quiet := mustDFS(t, g, start)
			spy := &emitSpy{}
			loud, err := g.DFS(start, spy)
			if err != nil {
				t.Fatalf("DFS(%d, directed=%v): %v", start, directed, err)
			}
			if !equalInts(quiet, loud) {
				t.Fatalf("directed=%v, старт %d: тихий режим %v, с эмиттером %v", directed, start, quiet, loud)
			}
		}
	}
}

// TestDFSEventSequence — события на известном графе: по событию на вход
// в вершину, каждую проверку элемента списка смежности и выход; на графе
// выше событие Edge 0→2 случается после возврата из поддерева вершины 1.
func TestDFSEventSequence(t *testing.T) {
	g := mustEdges(t, 3, []graphs.Edge{{U: 0, V: 1}, {U: 1, V: 2}}, false)
	// adj: 0:[1], 1:[0, 2], 2:[1]; DFS(0): вход 0, ребро 0-1, вход 1,
	// ребро 1-0 (пропуск), ребро 1-2, вход 2, ребро 2-1 (пропуск),
	// выход 2, выход 1, выход 0.
	want := []graphs.DFSEvent{
		{Kind: graphs.DFSEnter, V: 0},
		{Kind: graphs.DFSEdge, V: 0, U: 1},
		{Kind: graphs.DFSEnter, V: 1},
		{Kind: graphs.DFSEdge, V: 1, U: 0},
		{Kind: graphs.DFSEdge, V: 1, U: 2},
		{Kind: graphs.DFSEnter, V: 2},
		{Kind: graphs.DFSEdge, V: 2, U: 1},
		{Kind: graphs.DFSExit, V: 2},
		{Kind: graphs.DFSExit, V: 1},
		{Kind: graphs.DFSExit, V: 0},
	}

	spy := &emitSpy{}
	if _, err := g.DFS(0, spy); err != nil {
		t.Fatalf("DFS(0) неожиданная ошибка: %v", err)
	}
	if len(spy.events) != len(want) {
		t.Fatalf("событий %d, ожидалось %d: %v", len(spy.events), len(want), spy.events)
	}
	for i, w := range want {
		if spy.events[i] != w {
			t.Fatalf("событие %d = %+v, ожидалось %+v", i, spy.events[i], w)
		}
	}
}

// dfsStateTracker — зеркало кадровой обвязки: восстанавливает из событий
// путь рекурсии и состояние visited. Доказывает контракт ADR-0001: событий
// достаточно для кадров, внутренности алгоритма не нужны.
type dfsStateTracker struct {
	visited map[int]bool
	path    []int
}

func newDFSStateTracker() *dfsStateTracker {
	return &dfsStateTracker{visited: map[int]bool{}}
}

func (t *dfsStateTracker) Emit(ev graphs.DFSEvent) {
	switch ev.Kind {
	case graphs.DFSEnter:
		t.visited[ev.V] = true
		t.path = append(t.path, ev.V)
	case graphs.DFSExit:
		t.path = t.path[:len(t.path)-1]
	}
}

// TestDFSEventsCarryPathAndVisited — путь рекурсии и состояние visited
// восстанавливаются из событий: на входе в вершину 3 путь — 0→1→3, посещены
// 0, 1 и 3 (вершина 2 ещё нет); после последнего выхода путь пуст, посещены
// все достижимые. Проверка — реплей префикса событий, как это делает
// кадровая обвязка.
func TestDFSEventsCarryPathAndVisited(t *testing.T) {
	g := mustEdges(t, 4, []graphs.Edge{{U: 0, V: 1}, {U: 0, V: 2}, {U: 1, V: 3}, {U: 2, V: 3}}, false)

	spy := &emitSpy{}
	if _, err := g.DFS(0, spy); err != nil {
		t.Fatalf("DFS(0) неожиданная ошибка: %v", err)
	}

	// Реплей до входа в вершину 3 включительно.
	enter3 := -1
	for i, ev := range spy.events {
		if ev.Kind == graphs.DFSEnter && ev.V == 3 {
			enter3 = i
			break
		}
	}
	if enter3 < 0 {
		t.Fatalf("событие входа в вершину 3 не найдено: %v", spy.events)
	}
	mid := newDFSStateTracker()
	for _, ev := range spy.events[:enter3+1] {
		mid.Emit(ev)
	}
	if got, want := len(mid.path), 3; got != want {
		t.Fatalf("глубина пути рекурсии на входе в 3 = %d, ожидалось %d (0→1→3)", got, want)
	}
	for i, v := range []int{0, 1, 3} {
		if mid.path[i] != v {
			t.Fatalf("путь рекурсии на входе в 3 = %v, ожидался [0 1 3]", mid.path)
		}
		if !mid.visited[v] {
			t.Fatalf("вершина %d не отмечена visited на входе в 3", v)
		}
	}
	if mid.visited[2] {
		t.Fatalf("вершина 2 не могла быть посещена на входе в 3")
	}

	// Полный реплей: обход завершён — путь рекурсии пуст, посещены все
	// достижимые из старта вершины.
	end := newDFSStateTracker()
	for _, ev := range spy.events {
		end.Emit(ev)
	}
	if len(end.path) != 0 {
		t.Fatalf("после завершения обхода путь рекурсии = %v, ожидался пустой", end.path)
	}
	for _, v := range []int{0, 1, 2, 3} {
		if !end.visited[v] {
			t.Fatalf("вершина %d не отмечена visited после завершения", v)
		}
	}
}

// TestDFSInvalidStart — несуществующая стартовая вершина: ошибка, без
// паники и без событий.
func TestDFSInvalidStart(t *testing.T) {
	g := mustEdges(t, 2, []graphs.Edge{{U: 0, V: 1}}, false)

	if _, err := g.DFS(2, nil); !errors.Is(err, graphs.ErrVertexNotFound) {
		t.Fatalf("DFS(2) = ошибка %v, ожидалась ErrVertexNotFound", err)
	}
	if _, err := g.DFS(-1, nil); !errors.Is(err, graphs.ErrVertexNotFound) {
		t.Fatalf("DFS(-1) = ошибка %v, ожидалась ErrVertexNotFound", err)
	}

	spy := &emitSpy{}
	if _, err := g.DFS(5, spy); !errors.Is(err, graphs.ErrVertexNotFound) {
		t.Fatalf("DFS(5) = ошибка %v, ожидалась ErrVertexNotFound", err)
	}
	if len(spy.events) != 0 {
		t.Fatalf("невалидный старт дал события: %v", spy.events)
	}
}

// TestDFSLongPathRecursion — цепочка из 50 вершин: рекурсия не упирается
// в локальные пределы, порядок точный (вершина 49 посещается последней).
func TestDFSLongPathRecursion(t *testing.T) {
	const n = 50
	edges := make([]graphs.Edge, 0, n-1)
	for u := 0; u < n-1; u++ {
		edges = append(edges, graphs.Edge{U: u, V: u + 1})
	}
	g := mustEdges(t, n, edges, false)

	order := mustDFS(t, g, 0)
	if len(order) != n {
		t.Fatalf("посещений %d, ожидалось %d", len(order), n)
	}
	for i, v := range order {
		if v != i {
			t.Fatalf("порядок[%d] = %d, ожидалось %d", i, v, i)
		}
	}
}

// Пример использования тихого режима как обычной библиотеки (без визуализации).
func ExampleGraph_DFS() {
	g, _ := graphs.NewFromEdges(4, []graphs.Edge{{U: 0, V: 1}, {U: 0, V: 2}, {U: 2, V: 3}}, true)
	order, _ := g.DFS(0, nil)
	fmt.Println(order)
	// Output: [0 1 2 3]
}
