package graphs_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/EvgeniiIvanov/algo/algorithms/graphs"
)

// bfsSpy — эмиттер-шпион BFS: собирает события для проверок последовательности.
type bfsSpy struct {
	events []graphs.BFSEvent
}

func (s *bfsSpy) Emit(ev graphs.BFSEvent) {
	s.events = append(s.events, ev)
}

// mustBFS — тихий режим: результат без ошибок.
func mustBFS(t *testing.T, g *graphs.Graph, start int) *graphs.BFSResult {
	t.Helper()

	res, err := g.BFS(start, nil)
	if err != nil {
		t.Fatalf("BFS(%d) неожиданная ошибка: %v", start, err)
	}
	return res
}

// TestBFSQuietConnected — связный undirected-граф: порядок обхода —
// фактический порядок извлечения из очереди (по слоям), расстояния —
// длины кратчайших путей, предки фиксируют дерево обхода.
func TestBFSQuietConnected(t *testing.T) {
	// 0: [1, 2], 1: [0, 3], 2: [0, 3], 3: [1, 2]
	g := mustEdges(t, 4, []graphs.Edge{{U: 0, V: 1}, {U: 0, V: 2}, {U: 1, V: 3}, {U: 2, V: 3}}, false)

	res := mustBFS(t, g, 0)
	if got, want := res.Order, []int{0, 1, 2, 3}; !equalInts(got, want) {
		t.Fatalf("BFS(0).Order = %v, ожидалось %v", got, want)
	}
	if got, want := res.Dist, []int{0, 1, 1, 2}; !equalInts(got, want) {
		t.Fatalf("BFS(0).Dist = %v, ожидалось %v", got, want)
	}
	if got, want := res.Parent, []int{-1, 0, 0, 1}; !equalInts(got, want) {
		t.Fatalf("BFS(0).Parent = %v, ожидалось %v", got, want)
	}

	// Старт с вершины 2: слой соседей [0, 3], вершина 1 извлекается
	// последней, хотя её номер меньше — порядок не сортировка по возрастанию.
	res = mustBFS(t, g, 2)
	if got, want := res.Order, []int{2, 0, 3, 1}; !equalInts(got, want) {
		t.Fatalf("BFS(2).Order = %v, ожидалось %v", got, want)
	}
	if got, want := res.Dist, []int{1, 2, 0, 1}; !equalInts(got, want) {
		t.Fatalf("BFS(2).Dist = %v, ожидалось %v", got, want)
	}
}

// TestBFSQuietDisconnectedAndIsolated — несвязный граф и изолированная
// вершина: недостижимые не входят в порядок и имеют Dist=-1, Parent=-1.
func TestBFSQuietDisconnectedAndIsolated(t *testing.T) {
	// Компоненты {0, 1} и {3, 4}, вершина 2 изолирована.
	g := mustEdges(t, 5, []graphs.Edge{{U: 0, V: 1}, {U: 3, V: 4}}, false)

	res := mustBFS(t, g, 0)
	if got, want := res.Order, []int{0, 1}; !equalInts(got, want) {
		t.Fatalf("BFS(0).Order = %v, ожидалось %v — чужая компонента не обходится", got, want)
	}
	if got, want := res.Dist, []int{0, 1, -1, -1, -1}; !equalInts(got, want) {
		t.Fatalf("BFS(0).Dist = %v, ожидалось %v", got, want)
	}
	if got, want := res.Parent, []int{-1, 0, -1, -1, -1}; !equalInts(got, want) {
		t.Fatalf("BFS(0).Parent = %v, ожидалось %v", got, want)
	}

	// Старт из изолированной вершины: обход из одной вершины, расстояние 0.
	res = mustBFS(t, g, 2)
	if got, want := res.Order, []int{2}; !equalInts(got, want) {
		t.Fatalf("BFS(2).Order = %v, ожидалось %v", got, want)
	}
	if got, want := res.Dist, []int{-1, -1, 0, -1, -1}; !equalInts(got, want) {
		t.Fatalf("BFS(2).Dist = %v, ожидалось %v", got, want)
	}
}

// TestBFSQuietDirected — directed-граф: движение только по стрелкам,
// обратное ребро не делает вершину достижимой.
func TestBFSQuietDirected(t *testing.T) {
	// 0→1, 0→2, 2→0; вершина 3 изолирована.
	g := mustEdges(t, 4, []graphs.Edge{{U: 0, V: 1}, {U: 0, V: 2}, {U: 2, V: 0}}, true)

	res := mustBFS(t, g, 0)
	if got, want := res.Order, []int{0, 1, 2}; !equalInts(got, want) {
		t.Fatalf("BFS(0).Order = %v, ожидалось %v", got, want)
	}
	if got, want := res.Dist, []int{0, 1, 1, -1}; !equalInts(got, want) {
		t.Fatalf("BFS(0).Dist = %v, ожидалось %v", got, want)
	}

	// Из вершины 1 нет исходящих рёбер: вершина 0 недостижима, хотя 0→1 есть.
	res = mustBFS(t, g, 1)
	if got, want := res.Order, []int{1}; !equalInts(got, want) {
		t.Fatalf("BFS(1).Order = %v, ожидалось %v", got, want)
	}
	if got, want := res.Dist, []int{-1, 0, -1, -1}; !equalInts(got, want) {
		t.Fatalf("BFS(1).Dist = %v, ожидалось %v", got, want)
	}
}

// TestBFSLoop — петля не ломает обход: одна проверка петли, повторной
// постановки в очередь нет.
func TestBFSLoop(t *testing.T) {
	g := mustEdges(t, 2, []graphs.Edge{{U: 0, V: 0}, {U: 0, V: 1}}, true)

	res := mustBFS(t, g, 0)
	if got, want := res.Order, []int{0, 1}; !equalInts(got, want) {
		t.Fatalf("BFS(0).Order = %v, ожидалось %v", got, want)
	}
	if got, want := res.Dist, []int{0, 1}; !equalInts(got, want) {
		t.Fatalf("BFS(0).Dist = %v, ожидалось %v", got, want)
	}

	spy := &bfsSpy{}
	if _, err := g.BFS(0, spy); err != nil {
		t.Fatalf("BFS(0) с эмиттером неожиданная ошибка: %v", err)
	}
	loops, enqueues0 := 0, 0
	for _, ev := range spy.events {
		if ev.Kind == graphs.BFSInspect && ev.V == 0 && ev.U == 0 {
			loops++
		}
		if ev.Kind == graphs.BFSEnqueue && ev.V == 0 {
			enqueues0++
		}
	}
	if loops != 1 {
		t.Fatalf("петля 0→0 дала %d событий проверки, ожидалось 1", loops)
	}
	if enqueues0 != 1 {
		t.Fatalf("вершина 0 поставлена в очередь %d раз, ожидалось 1", enqueues0)
	}
}

// TestBFSQuietMatchesEmitter — тихий режим и режим с эмиттером дают один
// и тот же результат (ADR-0001: одно и то же выполнение).
func TestBFSQuietMatchesEmitter(t *testing.T) {
	for _, directed := range []bool{false, true} {
		g := mustEdges(t, 5, []graphs.Edge{{U: 0, V: 1}, {U: 1, V: 2}, {U: 3, V: 4}}, directed)
		for start := 0; start < 5; start++ {
			quiet := mustBFS(t, g, start)
			spy := &bfsSpy{}
			loud, err := g.BFS(start, spy)
			if err != nil {
				t.Fatalf("BFS(%d, directed=%v): %v", start, directed, err)
			}
			if !equalInts(quiet.Order, loud.Order) || !equalInts(quiet.Dist, loud.Dist) || !equalInts(quiet.Parent, loud.Parent) {
				t.Fatalf("directed=%v, старт %d: тихий режим %+v, с эмиттером %+v", directed, start, quiet, loud)
			}
		}
	}
}

// TestBFSEventSequence — точная последовательность событий на известном
// графе: Enqueue несёт расстояние и отметку visited, Inspect — состояние
// соседа до возможной постановки, Dequeue извлекает в порядке обхода.
func TestBFSEventSequence(t *testing.T) {
	g := mustEdges(t, 3, []graphs.Edge{{U: 0, V: 1}, {U: 1, V: 2}}, false)
	// adj: 0:[1], 1:[0,2], 2:[1].
	want := []graphs.BFSEvent{
		{Kind: graphs.BFSEnqueue, V: 0, U: -1, Dist: 0, Visited: true},
		{Kind: graphs.BFSDequeue, V: 0, U: -1, Dist: 0, Visited: true},
		{Kind: graphs.BFSInspect, V: 0, U: 1, Dist: -1, Visited: false},
		{Kind: graphs.BFSEnqueue, V: 1, U: -1, Dist: 1, Visited: true},
		{Kind: graphs.BFSDequeue, V: 1, U: -1, Dist: 1, Visited: true},
		{Kind: graphs.BFSInspect, V: 1, U: 0, Dist: 0, Visited: true},
		{Kind: graphs.BFSInspect, V: 1, U: 2, Dist: -1, Visited: false},
		{Kind: graphs.BFSEnqueue, V: 2, U: -1, Dist: 2, Visited: true},
		{Kind: graphs.BFSDequeue, V: 2, U: -1, Dist: 2, Visited: true},
		{Kind: graphs.BFSInspect, V: 2, U: 1, Dist: 1, Visited: true},
	}

	spy := &bfsSpy{}
	if _, err := g.BFS(0, spy); err != nil {
		t.Fatalf("BFS(0) неожиданная ошибка: %v", err)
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

// TestBFSEnqueueOncePerVertex — единственность постановки в очередь:
// каждая достижимая вершина получает ровно один Enqueue и один Dequeue,
// недостижимая — ни одного; проверок ровно по числу элементов списков
// смежности достижимых вершин (верхняя граница потока 2V + 2E).
func TestBFSEnqueueOncePerVertex(t *testing.T) {
	// Квадрат с петлёй на вершине 1 и изолированной вершиной 4.
	g := mustEdges(t, 5, []graphs.Edge{
		{U: 0, V: 1}, {U: 0, V: 2}, {U: 1, V: 3}, {U: 2, V: 3}, {U: 1, V: 1},
	}, false)

	spy := &bfsSpy{}
	res, err := g.BFS(0, spy)
	if err != nil {
		t.Fatalf("BFS(0) неожиданная ошибка: %v", err)
	}

	enqueue, dequeue, inspect := map[int]int{}, map[int]int{}, map[int]int{}
	for _, ev := range spy.events {
		switch ev.Kind {
		case graphs.BFSEnqueue:
			enqueue[ev.V]++
		case graphs.BFSDequeue:
			dequeue[ev.V]++
		case graphs.BFSInspect:
			inspect[ev.V]++
		}
	}
	for v := 0; v < 4; v++ {
		if enqueue[v] != 1 || dequeue[v] != 1 {
			t.Fatalf("вершина %d: Enqueue=%d, Dequeue=%d, ожидается по 1", v, enqueue[v], dequeue[v])
		}
		nbrs, _ := g.Neighbors(v)
		if inspect[v] != len(nbrs) {
			t.Fatalf("вершина %d: проверок %d, ожидается %d (по элементам списка)", v, inspect[v], len(nbrs))
		}
	}
	if enqueue[4] != 0 || dequeue[4] != 0 || inspect[4] != 0 {
		t.Fatalf("недостижимая вершина 4 получила события: Enqueue=%d, Dequeue=%d, Inspect=%d", enqueue[4], dequeue[4], inspect[4])
	}
	// Всего событий: 2V достижимых + сумма длин их списков (8 записей
	// квадрата + 1 запись петли).
	if got, want := len(spy.events), 2*len(res.Order)+9; got != want {
		t.Fatalf("событий %d, ожидалось %d", got, want)
	}
}

// bfsStateTracker — зеркало кадровой обвязки: восстанавливает из событий
// очередь, расстояния и visited. Доказывает контракт ADR-0001: событий
// достаточно для кадров, внутренности алгоритма не нужны.
type bfsStateTracker struct {
	queue   []int
	dist    map[int]int
	visited map[int]bool
}

func newBFSStateTracker() *bfsStateTracker {
	return &bfsStateTracker{dist: map[int]int{}, visited: map[int]bool{}}
}

func (t *bfsStateTracker) Emit(ev graphs.BFSEvent) {
	switch ev.Kind {
	case graphs.BFSEnqueue:
		t.queue = append(t.queue, ev.V)
		t.dist[ev.V] = ev.Dist
		t.visited[ev.V] = true
	case graphs.BFSDequeue:
		t.queue = t.queue[1:]
	}
}

// TestBFSEventsCarryQueueAndDist — очередь и расстояния восстанавливаются
// из событий реплеем префикса, как это делает кадровая обвязка.
func TestBFSEventsCarryQueueAndDist(t *testing.T) {
	g := mustEdges(t, 4, []graphs.Edge{{U: 0, V: 1}, {U: 0, V: 2}, {U: 1, V: 3}, {U: 2, V: 3}}, false)

	spy := &bfsSpy{}
	res, err := g.BFS(0, spy)
	if err != nil {
		t.Fatalf("BFS(0) неожиданная ошибка: %v", err)
	}

	// Реплей до извлечения вершины 1 включительно: очередь [2],
	// посещены 0, 1, 2, расстояния [0, 1, 1, -1].
	dequeue1 := -1
	for i, ev := range spy.events {
		if ev.Kind == graphs.BFSDequeue && ev.V == 1 {
			dequeue1 = i
			break
		}
	}
	if dequeue1 < 0 {
		t.Fatalf("событие извлечения вершины 1 не найдено: %v", spy.events)
	}
	mid := newBFSStateTracker()
	for _, ev := range spy.events[:dequeue1+1] {
		mid.Emit(ev)
	}
	if got, want := mid.queue, []int{2}; !equalInts(got, want) {
		t.Fatalf("очередь на извлечении 1 = %v, ожидалась %v", got, want)
	}
	for v, want := range map[int]int{0: 0, 1: 1, 2: 1} {
		if mid.dist[v] != want || !mid.visited[v] {
			t.Fatalf("вершина %d на извлечении 1: dist=%d, visited=%v, ожидалось dist=%d, visited=true", v, mid.dist[v], mid.visited[v], want)
		}
	}
	if mid.visited[3] {
		t.Fatalf("вершина 3 не могла быть посещена на извлечении 1")
	}

	// Полный реплей: очередь пуста, расстояния совпадают с результатом.
	end := newBFSStateTracker()
	for _, ev := range spy.events {
		end.Emit(ev)
	}
	if len(end.queue) != 0 {
		t.Fatalf("после завершения очередь = %v, ожидалась пустая", end.queue)
	}
	for v, want := range res.Dist {
		if want >= 0 && end.dist[v] != want {
			t.Fatalf("dist[%d] из событий = %d, результат BFS = %d", v, end.dist[v], want)
		}
	}
}

// TestBFSPath — восстановление кратчайшего пути по предкам: путь ведёт
// от старта к цели по рёбрам графа, длина равна расстоянию BFS.
func TestBFSPath(t *testing.T) {
	g := mustEdges(t, 4, []graphs.Edge{{U: 0, V: 1}, {U: 0, V: 2}, {U: 1, V: 3}, {U: 2, V: 3}}, false)
	res := mustBFS(t, g, 0)

	path, ok := res.Path(0, 3)
	if !ok {
		t.Fatalf("Path(0, 3) = пути нет, ожидался кратчайший путь")
	}
	if got, want := path, []int{0, 1, 3}; !equalInts(got, want) {
		t.Fatalf("Path(0, 3) = %v, ожидалось %v (предок вершины 3 — вершина 1)", got, want)
	}
	if len(path) != res.Dist[3]+1 {
		t.Fatalf("длина пути %d, ожидалась Dist[3]+1 = %d", len(path), res.Dist[3]+1)
	}
	for i := 0; i+1 < len(path); i++ {
		if !g.HasEdge(path[i], path[i+1]) {
			t.Fatalf("путь %v: ребра %d→%d нет в графе", path, path[i], path[i+1])
		}
	}

	// Цель, равная старту: путь из одной вершины.
	path, ok = res.Path(0, 0)
	if !ok {
		t.Fatalf("Path(0, 0) = пути нет, ожидался путь из одной вершины")
	}
	if got, want := path, []int{0}; !equalInts(got, want) {
		t.Fatalf("Path(0, 0) = %v, ожидалось %v", got, want)
	}
}

// TestBFSPathUnreachable — недостижимая цель: нормальный результат
// «пути нет» (nil, false), не ошибка и не паника.
func TestBFSPathUnreachable(t *testing.T) {
	// Компоненты {0, 1} и {3, 4}, вершина 2 изолирована.
	g := mustEdges(t, 5, []graphs.Edge{{U: 0, V: 1}, {U: 3, V: 4}}, false)
	res := mustBFS(t, g, 0)

	for _, target := range []int{2, 3, 4} {
		if path, ok := res.Path(0, target); ok || path != nil {
			t.Fatalf("Path(0, %d) = (%v, %v), ожидалось (nil, false) — цель недостижима", target, path, ok)
		}
	}
}

// TestBFSPathWrongStartAndBadTarget — start обязан совпадать с источником
// запуска; чужой start и некорректный target дают «пути нет», а не путь
// от чужого источника и не панику.
func TestBFSPathWrongStartAndBadTarget(t *testing.T) {
	g := mustEdges(t, 4, []graphs.Edge{{U: 0, V: 1}, {U: 1, V: 2}, {U: 2, V: 3}}, false)
	res := mustBFS(t, g, 0)

	cases := [][2]int{
		{1, 3},  // достижимая вершина, но не источник запуска
		{3, 3},  // цель как чужой старт
		{-1, 3}, // некорректный start
		{99, 3}, // start вне диапазона
		{0, -1}, // некорректный target
		{0, 4},  // target вне диапазона
	}
	for _, c := range cases {
		if path, ok := res.Path(c[0], c[1]); ok || path != nil {
			t.Fatalf("Path(%d, %d) = (%v, %v), ожидалось (nil, false)", c[0], c[1], path, ok)
		}
	}
}

// TestBFSPathLengthEqualsDistance — на цепочке с хордой длина пути до
// каждой достижимой цели равна расстоянию BFS, путь идёт по рёбрам.
func TestBFSPathLengthEqualsDistance(t *testing.T) {
	// Цепочка 0-1-2-3-4-5 и хорда 0-3: короткий путь до 3 идёт напрямую.
	g := mustEdges(t, 6, []graphs.Edge{
		{U: 0, V: 1}, {U: 1, V: 2}, {U: 2, V: 3}, {U: 3, V: 4}, {U: 4, V: 5}, {U: 0, V: 3},
	}, false)
	res := mustBFS(t, g, 0)

	for target := 0; target < 6; target++ {
		path, ok := res.Path(0, target)
		if !ok {
			t.Fatalf("Path(0, %d) = пути нет, вершина достижима", target)
		}
		if len(path) != res.Dist[target]+1 {
			t.Fatalf("Path(0, %d): длина %d, ожидалась %d", target, len(path), res.Dist[target]+1)
		}
		if path[0] != 0 || path[len(path)-1] != target {
			t.Fatalf("Path(0, %d) = %v — неверные концы пути", target, path)
		}
		for i := 0; i+1 < len(path); i++ {
			if !g.HasEdge(path[i], path[i+1]) {
				t.Fatalf("Path(0, %d) = %v: ребра %d→%d нет", target, path, path[i], path[i+1])
			}
		}
	}
	// Хорда даёт кратчайший путь до 3: 0→3, а не цепочку через 1 и 2.
	if got, want := res.Dist[3], 1; got != want {
		t.Fatalf("Dist[3] = %d, ожидалось %d (хорда 0-3)", got, want)
	}
}

// TestBFSInvalidStart — несуществующая стартовая вершина: ошибка, без
// паники и без событий.
func TestBFSInvalidStart(t *testing.T) {
	g := mustEdges(t, 2, []graphs.Edge{{U: 0, V: 1}}, false)

	if _, err := g.BFS(2, nil); !errors.Is(err, graphs.ErrVertexNotFound) {
		t.Fatalf("BFS(2) = ошибка %v, ожидалась ErrVertexNotFound", err)
	}
	if _, err := g.BFS(-1, nil); !errors.Is(err, graphs.ErrVertexNotFound) {
		t.Fatalf("BFS(-1) = ошибка %v, ожидалась ErrVertexNotFound", err)
	}

	spy := &bfsSpy{}
	if _, err := g.BFS(5, spy); !errors.Is(err, graphs.ErrVertexNotFound) {
		t.Fatalf("BFS(5) = ошибка %v, ожидалась ErrVertexNotFound", err)
	}
	if len(spy.events) != 0 {
		t.Fatalf("невалидный старт дал события: %v", spy.events)
	}
}

// Пример использования тихого режима как обычной библиотеки (без визуализации).
func ExampleGraph_BFS() {
	g, _ := graphs.NewFromEdges(4, []graphs.Edge{{U: 0, V: 1}, {U: 0, V: 2}, {U: 1, V: 3}, {U: 2, V: 3}}, false)
	res, _ := g.BFS(0, nil)
	fmt.Println(res.Order)
	fmt.Println(res.Dist)
	// Output:
	// [0 1 2 3]
	// [0 1 1 2]
}

// Пример восстановления кратчайшего пути по предкам.
func ExampleBFSResult_Path() {
	g, _ := graphs.NewFromEdges(4, []graphs.Edge{{U: 0, V: 1}, {U: 0, V: 2}, {U: 1, V: 3}, {U: 2, V: 3}}, false)
	res, _ := g.BFS(0, nil)
	path, ok := res.Path(0, 3)
	fmt.Println(path, ok)
	// Output:
	// [0 1 3] true
}
