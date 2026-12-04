package graphs_test

import (
	"errors"
	"fmt"
	"math"
	"testing"

	"github.com/EvgeniiIvanov/algo/algorithms/graphs"
	"github.com/EvgeniiIvanov/algo/algorithms/structures"
)

// dijkstraSpy — эмиттер-шпион Дейкстры: собирает события для проверок.
type dijkstraSpy struct {
	events []graphs.DijkstraEvent
}

func (s *dijkstraSpy) Emit(ev graphs.DijkstraEvent) {
	s.events = append(s.events, ev)
}

// mustDijkstra — тихий режим: результат без ошибок.
func mustDijkstra(t *testing.T, g *graphs.WeightedGraph, start int) *graphs.DijkstraResult {
	t.Helper()
	res, err := graphs.Run(g, start, nil)
	if err != nil {
		t.Fatalf("Run(%d) неожиданная ошибка: %v", start, err)
	}
	return res
}

func equalItems(got, want []structures.Item) bool {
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

// dijkstraStateTracker — зеркало кадровой обвязки: восстанавливает из
// событий расстояния, предков, порядок обработанных вершин и точный массив
// кучи. Доказывает контракт ADR-0001: событий достаточно для кадров, а
// очередь после каждой вставки/извлечения приходит готовым снимком.
type dijkstraStateTracker struct {
	t           *testing.T
	dist        []int64
	prev        []int
	processed   []int
	processedAt []bool
	heap        *structures.MinHeap
}

func newDijkstraStateTracker(t *testing.T, n int) *dijkstraStateTracker {
	t.Helper()
	return &dijkstraStateTracker{
		t:           t,
		dist:        make([]int64, n),
		prev:        make([]int, n),
		processedAt: make([]bool, n),
		heap:        structures.NewMinHeap(),
	}
}

func (s *dijkstraStateTracker) Emit(ev graphs.DijkstraEvent) {
	switch e := ev.(type) {
	case graphs.DijkstraInit:
		if len(e.Distance) != len(s.dist) || len(e.Prev) != len(s.prev) {
			s.t.Fatalf("DijkstraInit: длины Distance/Prev = %d/%d, ожидалось %d/%d", len(e.Distance), len(e.Prev), len(s.dist), len(s.prev))
		}
		copy(s.dist, e.Distance)
		copy(s.prev, e.Prev)
	case graphs.DijkstraPush:
		s.heap.Push(e.Item)
		s.assertQueue(e.Queue)
	case graphs.DijkstraPop:
		got, err := s.heap.Pop()
		if err != nil {
			s.t.Fatalf("DijkstraPop: теневая куча пуста, событие %+v", e)
		}
		if got != e.Item {
			s.t.Fatalf("DijkstraPop.Item = %+v, теневая куча дала %+v", e.Item, got)
		}
		stale := s.processedAt[got.Value] || got.Priority != s.dist[got.Value]
		if e.Stale != stale {
			s.t.Fatalf("DijkstraPop(%+v): Stale=%v, ожидалось %v", got, e.Stale, stale)
		}
		if !e.Stale {
			s.processedAt[got.Value] = true
			s.processed = append(s.processed, got.Value)
		}
		s.assertQueue(e.Queue)
	case graphs.DijkstraEdge:
		if s.dist[e.U] != e.DistU {
			s.t.Fatalf("DijkstraEdge %d→%d: DistU=%d, по событиям %d", e.U, e.V, e.DistU, s.dist[e.U])
		}
		if s.dist[e.V] != e.DistV {
			s.t.Fatalf("DijkstraEdge %d→%d: DistV=%d, по событиям %d", e.U, e.V, e.DistV, s.dist[e.V])
		}
	case graphs.DijkstraRelax:
		if s.dist[e.V] != e.Old {
			s.t.Fatalf("DijkstraRelax %d→%d: Old=%d, по событиям %d", e.U, e.V, e.Old, s.dist[e.V])
		}
		if e.Cand != e.New {
			s.t.Fatalf("DijkstraRelax %d→%d: Cand=%d, New=%d, ожидалось равенство", e.U, e.V, e.Cand, e.New)
		}
		s.dist[e.V] = e.New
		s.prev[e.V] = e.U
	case graphs.DijkstraNoRelax:
		if s.dist[e.V] != e.Cur {
			s.t.Fatalf("DijkstraNoRelax %d→%d: Cur=%d, по событиям %d", e.U, e.V, e.Cur, s.dist[e.V])
		}
		if e.Cand < e.Cur {
			s.t.Fatalf("DijkstraNoRelax %d→%d: Cand=%d < Cur=%d — должно было быть строгое улучшение", e.U, e.V, e.Cand, e.Cur)
		}
	default:
		s.t.Fatalf("неизвестное событие Дейкстры: %T", ev)
	}
}

func (s *dijkstraStateTracker) assertQueue(want []structures.Item) {
	s.t.Helper()
	if got := s.heap.Items(); !equalItems(got, want) {
		s.t.Fatalf("снимок очереди = %v, теневая куча = %v", want, got)
	}
}

func TestDijkstraUndirectedShortestPaths(t *testing.T) {
	// 0-1 (4), 0-2 (1), 2-1 (2), 1-3 (1), 2-3 (5), 3-4 (3).
	// Кратчайший путь 0→4: 0→2→1→3→4 стоимостью 7, а не 0→1→3→4 (8).
	g := mustWeightedEdges(t, 5, []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 4},
		{U: 0, V: 2, Weight: 1},
		{U: 2, V: 1, Weight: 2},
		{U: 1, V: 3, Weight: 1},
		{U: 2, V: 3, Weight: 5},
		{U: 3, V: 4, Weight: 3},
	}, false)

	res := mustDijkstra(t, g, 0)
	if got, want := res.Dist, []int64{0, 3, 1, 4, 7}; !equalInt64s(got, want) {
		t.Fatalf("Dist = %v, ожидалось %v", got, want)
	}
	if got, want := res.Prev, []int{-1, 2, 0, 1, 3}; !equalInts(got, want) {
		t.Fatalf("Prev = %v, ожидалось %v", got, want)
	}

	path, ok := res.Path(0, 4)
	if !ok {
		t.Fatalf("Path(0, 4) = пути нет, ожидался кратчайший путь")
	}
	if got, want := path, []int{0, 2, 1, 3, 4}; !equalInts(got, want) {
		t.Fatalf("Path(0, 4) = %v, ожидалось %v", got, want)
	}
	var weight int64
	for i := 0; i+1 < len(path); i++ {
		w, ok := g.Weight(path[i], path[i+1])
		if !ok {
			t.Fatalf("путь %v: ребра %d→%d нет в графе", path, path[i], path[i+1])
		}
		weight += w
	}
	if weight != res.Dist[4] {
		t.Fatalf("вес пути %v = %d, Dist[4] = %d", path, weight, res.Dist[4])
	}

	// Старт как цель — путь из одной вершины.
	path, ok = res.Path(0, 0)
	if !ok || !equalInts(path, []int{0}) {
		t.Fatalf("Path(0, 0) = (%v, %v), ожидалось ([0], true)", path, ok)
	}
}

func TestDijkstraDirectedAndUnreachable(t *testing.T) {
	// 0→1 (2), 1→2 (1), 3→0 (1); вершина 3 недостижима из 0.
	g := mustWeightedEdges(t, 4, []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 2},
		{U: 1, V: 2, Weight: 1},
		{U: 3, V: 0, Weight: 1},
	}, true)

	res0 := mustDijkstra(t, g, 0)
	if got, want := res0.Dist, []int64{0, 2, 3, -1}; !equalInt64s(got, want) {
		t.Fatalf("Run(0).Dist = %v, ожидалось %v", got, want)
	}
	if got, want := res0.Prev, []int{-1, 0, 1, -1}; !equalInts(got, want) {
		t.Fatalf("Run(0).Prev = %v, ожидалось %v", got, want)
	}
	if path, ok := res0.Path(0, 3); ok || path != nil {
		t.Fatalf("Path(0, 3) = (%v, %v), ожидалось (nil, false) — цель недостижима", path, ok)
	}
	if path, ok := res0.Path(0, 2); !ok || !equalInts(path, []int{0, 1, 2}) {
		t.Fatalf("Path(0, 2) = (%v, %v), ожидалось ([0 1 2], true)", path, ok)
	}

	// Из вершины 3 путь идёт по стрелкам: 3→0→1→2.
	res3 := mustDijkstra(t, g, 3)
	if got, want := res3.Dist, []int64{1, 3, 4, 0}; !equalInt64s(got, want) {
		t.Fatalf("Run(3).Dist = %v, ожидалось %v", got, want)
	}
	if path, ok := res3.Path(3, 2); !ok || !equalInts(path, []int{3, 0, 1, 2}) {
		t.Fatalf("Path(3, 2) = (%v, %v), ожидалось ([3 0 1 2], true)", path, ok)
	}
	// Path привязан к источнику именно этого запуска.
	if path, ok := res0.Path(3, 2); ok || path != nil {
		t.Fatalf("res0.Path(3, 2) = (%v, %v), ожидалось (nil, false) — чужой источник", path, ok)
	}
}

func TestDijkstraEqualCandidateKeepsPredecessor(t *testing.T) {
	// 0→1 и 0→2 по 1, оба ведут в 3 по 1: кандидат 2 для 3 приходит
	// дважды. При равном кандидате предок остаётся первым — вершина 1.
	// Ребро 3→4 весит 0.
	g := mustWeightedEdges(t, 5, []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 1},
		{U: 0, V: 2, Weight: 1},
		{U: 1, V: 3, Weight: 1},
		{U: 2, V: 3, Weight: 1},
		{U: 3, V: 4, Weight: 0},
	}, true)

	res := mustDijkstra(t, g, 0)
	if got, want := res.Dist, []int64{0, 1, 1, 2, 2}; !equalInt64s(got, want) {
		t.Fatalf("Dist = %v, ожидалось %v", got, want)
	}
	if got, want := res.Prev, []int{-1, 0, 0, 1, 3}; !equalInts(got, want) {
		t.Fatalf("Prev = %v, ожидалось %v (равный кандидат не меняет предка)", got, want)
	}
	if path, ok := res.Path(0, 4); !ok || !equalInts(path, []int{0, 1, 3, 4}) {
		t.Fatalf("Path(0, 4) = (%v, %v), ожидалось ([0 1 3 4], true)", path, ok)
	}

	spy := &dijkstraSpy{}
	if _, err := graphs.Run(g, 0, spy); err != nil {
		t.Fatalf("Run(0) с эмиттером неожиданная ошибка: %v", err)
	}
	relax13, noRelax23 := -1, -1
	var processed []int
	for i, ev := range spy.events {
		switch e := ev.(type) {
		case graphs.DijkstraPop:
			if !e.Stale {
				processed = append(processed, e.Item.Value)
			}
		case graphs.DijkstraRelax:
			if e.U == 1 && e.V == 3 {
				relax13 = i
				if e.Old != -1 || e.New != 2 || e.Cand != 2 {
					t.Fatalf("Relax(1→3) = %+v, ожидалось Old=-1, New=2, Cand=2", e)
				}
			}
		case graphs.DijkstraNoRelax:
			if e.U == 2 && e.V == 3 {
				noRelax23 = i
				if e.Cand != 2 || e.Cur != 2 {
					t.Fatalf("NoRelax(2→3) = %+v, ожидалось Cand=2, Cur=2", e)
				}
			}
		}
	}
	if relax13 < 0 || noRelax23 < 0 || relax13 > noRelax23 {
		t.Fatalf("ожидались Relax(1→3) до NoRelax(2→3), индексы %d и %d", relax13, noRelax23)
	}
	// При равном приоритете куча извлекает меньший ID: 1 раньше 2.
	if want := []int{0, 1, 2, 3, 4}; !equalInts(processed, want) {
		t.Fatalf("порядок обработки = %v, ожидалось %v (tie-break по ID)", processed, want)
	}
}

func TestDijkstraStaleEntriesSkipped(t *testing.T) {
	// 0→1 (10) кладёт устаревшую запись (10,1); после 0→2→1 расстояние
	// улучшается до 2, и в кучу добавляется (2,1). Устаревшая запись
	// извлекается последней и не должна повторно сканировать рёбра 1.
	g := mustWeightedEdges(t, 4, []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 10},
		{U: 0, V: 2, Weight: 1},
		{U: 2, V: 1, Weight: 1},
		{U: 1, V: 3, Weight: 1},
	}, true)

	res := mustDijkstra(t, g, 0)
	if got, want := res.Dist, []int64{0, 2, 1, 3}; !equalInt64s(got, want) {
		t.Fatalf("Dist = %v, ожидалось %v", got, want)
	}
	if got, want := res.Prev, []int{-1, 2, 0, 1}; !equalInts(got, want) {
		t.Fatalf("Prev = %v, ожидалось %v", got, want)
	}

	spy := &dijkstraSpy{}
	if _, err := graphs.Run(g, 0, spy); err != nil {
		t.Fatalf("Run(0) с эмиттером неожиданная ошибка: %v", err)
	}
	var stale []structures.Item
	edgesFrom1 := 0
	for _, ev := range spy.events {
		switch e := ev.(type) {
		case graphs.DijkstraPop:
			if e.Stale {
				stale = append(stale, e.Item)
				if len(e.Queue) != 0 {
					t.Fatalf("после последней устаревшей записи очередь = %v, ожидалась пустая", e.Queue)
				}
			}
		case graphs.DijkstraEdge:
			if e.U == 1 {
				edgesFrom1++
			}
		}
	}
	if len(stale) != 1 || stale[0] != (structures.Item{Priority: 10, Value: 1}) {
		t.Fatalf("устаревшие извлечения = %v, ожидалось одно (10,1)", stale)
	}
	if edgesFrom1 != 1 {
		t.Fatalf("рёбра вершины 1 проверены %d раз, ожидалось 1 — устаревшая запись не сканирует соседей", edgesFrom1)
	}
}

func TestDijkstraNegativeWeightsRejectedBeforeEvents(t *testing.T) {
	cases := []struct {
		name     string
		n        int
		edges    []graphs.WeightedEdge
		directed bool
	}{
		{
			name:     "отрицательное ребро в достижимой компоненте",
			n:        2,
			edges:    []graphs.WeightedEdge{{U: 0, V: 1, Weight: -1}},
			directed: true,
		},
		{
			name:     "отрицательное ребро в недостижимой компоненте",
			n:        4,
			edges:    []graphs.WeightedEdge{{U: 0, V: 1, Weight: 1}, {U: 2, V: 3, Weight: -5}},
			directed: true,
		},
		{
			name:     "отрицательная петля в undirected",
			n:        2,
			edges:    []graphs.WeightedEdge{{U: 1, V: 1, Weight: -3}},
			directed: false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := mustWeightedEdges(t, c.n, c.edges, c.directed)
			spy := &dijkstraSpy{}
			res, err := graphs.Run(g, 0, spy)
			if !errors.Is(err, graphs.ErrNegativeWeight) {
				t.Fatalf("Run(0) = (%v, %v), ожидалась ErrNegativeWeight", res, err)
			}
			if res != nil {
				t.Fatalf("Run(0) вернул результат %+v вместе с ошибкой", res)
			}
			if len(spy.events) != 0 {
				t.Fatalf("отрицательный вес дал события до ошибки: %v", spy.events)
			}
		})
	}
}

func TestDijkstraOverflow(t *testing.T) {
	max := int64(math.MaxInt64)

	// Максимальный вес ещё помещается в int64...
	boundary := mustWeightedEdges(t, 2, []graphs.WeightedEdge{{U: 0, V: 1, Weight: max}}, true)
	res := mustDijkstra(t, boundary, 0)
	if got, want := res.Dist, []int64{0, max}; !equalInt64s(got, want) {
		t.Fatalf("Boundary Dist = %v, ожидалось %v", got, want)
	}

	// ...а прибавление ещё одного ребра переполняет int64.
	g := mustWeightedEdges(t, 3, []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: max},
		{U: 1, V: 2, Weight: 1},
	}, true)
	spy := &dijkstraSpy{}
	res, err := graphs.Run(g, 0, spy)
	if !errors.Is(err, graphs.ErrDistanceOverflow) {
		t.Fatalf("Run(0) = (%v, %v), ожидалась ErrDistanceOverflow", res, err)
	}
	if res != nil {
		t.Fatalf("переполнение вернуло результат %+v вместе с ошибкой", res)
	}
	for _, ev := range spy.events {
		if relax, ok := ev.(graphs.DijkstraRelax); ok && relax.New < 0 {
			t.Fatalf("переполнение дало отрицательную релаксацию: %+v", relax)
		}
	}
}

func TestDijkstraIsolatedStartEmptyGraphAndInvalidStart(t *testing.T) {
	g := mustNewWeighted(t, 3, false)
	res := mustDijkstra(t, g, 1)
	if got, want := res.Dist, []int64{-1, 0, -1}; !equalInt64s(got, want) {
		t.Fatalf("Dist = %v, ожидалось %v", got, want)
	}
	if got, want := res.Prev, []int{-1, -1, -1}; !equalInts(got, want) {
		t.Fatalf("Prev = %v, ожидалось %v", got, want)
	}
	if path, ok := res.Path(1, 1); !ok || !equalInts(path, []int{1}) {
		t.Fatalf("Path(1, 1) = (%v, %v), ожидалось ([1], true)", path, ok)
	}
	if path, ok := res.Path(1, 0); ok || path != nil {
		t.Fatalf("Path(1, 0) = (%v, %v), ожидалось (nil, false)", path, ok)
	}

	empty := mustNewWeighted(t, 0, true)
	if _, err := graphs.Run(empty, 0, nil); !errors.Is(err, graphs.ErrVertexNotFound) {
		t.Fatalf("Run пустого графа = ошибка %v, ожидалась ErrVertexNotFound", err)
	}
	for _, start := range []int{-1, 3} {
		spy := &dijkstraSpy{}
		if _, err := graphs.Run(g, start, spy); !errors.Is(err, graphs.ErrVertexNotFound) {
			t.Fatalf("Run(%d) = ошибка %v, ожидалась ErrVertexNotFound", start, err)
		}
		if len(spy.events) != 0 {
			t.Fatalf("невалидный старт %d дал события: %v", start, spy.events)
		}
	}
}

func TestDijkstraPathContract(t *testing.T) {
	g := mustWeightedEdges(t, 4, []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 1},
		{U: 1, V: 2, Weight: 1},
		{U: 2, V: 3, Weight: 1},
	}, false)
	res := mustDijkstra(t, g, 0)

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

func TestDijkstraQuietMatchesEmitter(t *testing.T) {
	for _, directed := range []bool{false, true} {
		g := mustWeightedEdges(t, 6, []graphs.WeightedEdge{
			{U: 0, V: 1, Weight: 7},
			{U: 0, V: 2, Weight: 9},
			{U: 0, V: 5, Weight: 14},
			{U: 1, V: 2, Weight: 10},
			{U: 1, V: 3, Weight: 15},
			{U: 2, V: 3, Weight: 11},
			{U: 2, V: 5, Weight: 2},
			{U: 3, V: 4, Weight: 6},
			{U: 5, V: 4, Weight: 9},
		}, directed)

		for start := 0; start < g.N(); start++ {
			quiet := mustDijkstra(t, g, start)
			spy := &dijkstraSpy{}
			loud, err := graphs.Run(g, start, spy)
			if err != nil {
				t.Fatalf("Run(%d, directed=%v): %v", start, directed, err)
			}
			if !equalInt64s(quiet.Dist, loud.Dist) || !equalInts(quiet.Prev, loud.Prev) {
				t.Fatalf("directed=%v, старт %d: тихий режим %+v, с эмиттером %+v", directed, start, quiet, loud)
			}
			for target := 0; target < g.N(); target++ {
				quietPath, quietOK := quiet.Path(start, target)
				loudPath, loudOK := loud.Path(start, target)
				if quietOK != loudOK || !equalInts(quietPath, loudPath) {
					t.Fatalf("directed=%v, старт %d, цель %d: Path тихий (%v, %v), с эмиттером (%v, %v)", directed, start, target, quietPath, quietOK, loudPath, loudOK)
				}
			}
		}
	}
}

func TestDijkstraEventsReplayFrames(t *testing.T) {
	g := mustWeightedEdges(t, 6, []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 7},
		{U: 0, V: 2, Weight: 9},
		{U: 0, V: 5, Weight: 14},
		{U: 1, V: 2, Weight: 10},
		{U: 1, V: 3, Weight: 15},
		{U: 2, V: 3, Weight: 11},
		{U: 2, V: 5, Weight: 2},
		{U: 3, V: 4, Weight: 6},
		{U: 5, V: 4, Weight: 9},
	}, true)

	res := mustDijkstra(t, g, 0)
	spy := &dijkstraSpy{}
	if _, err := graphs.Run(g, 0, spy); err != nil {
		t.Fatalf("Run(0) с эмиттером неожиданная ошибка: %v", err)
	}

	tracker := newDijkstraStateTracker(t, g.N())
	for _, ev := range spy.events {
		tracker.Emit(ev)
	}

	if !equalInt64s(tracker.dist, res.Dist) {
		t.Fatalf("расстояния из событий = %v, результат = %v", tracker.dist, res.Dist)
	}
	if !equalInts(tracker.prev, res.Prev) {
		t.Fatalf("предки из событий = %v, результат = %v", tracker.prev, res.Prev)
	}
	if got, want := tracker.processed, []int{0, 1, 2, 5, 3, 4}; !equalInts(got, want) {
		t.Fatalf("порядок обработанных из событий = %v, ожидалось %v", got, want)
	}
	if !tracker.heap.IsEmpty() {
		t.Fatalf("после реплея теневая куча не пуста: %v", tracker.heap.Items())
	}
}

// Пример использования тихого режима как обычной библиотеки.
func ExampleRun() {
	g, _ := graphs.NewWeightedFromEdges(4, []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 1},
		{U: 1, V: 2, Weight: 2},
		{U: 0, V: 2, Weight: 5},
		{U: 2, V: 3, Weight: 1},
	}, true)
	res, _ := graphs.Run(g, 0, nil)
	fmt.Println(res.Dist)
	fmt.Println(res.Prev)
	// Output:
	// [0 1 3 4]
	// [-1 0 1 2]
}

// Пример восстановления кратчайшего пути по предкам.
func ExampleDijkstraResult_Path() {
	g, _ := graphs.NewWeightedFromEdges(4, []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 1},
		{U: 1, V: 2, Weight: 2},
		{U: 0, V: 2, Weight: 5},
		{U: 2, V: 3, Weight: 1},
	}, true)
	res, _ := graphs.Run(g, 0, nil)
	path, ok := res.Path(0, 3)
	fmt.Println(path, ok)
	// Output:
	// [0 1 2 3] true
}
