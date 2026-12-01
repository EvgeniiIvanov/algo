package graphs_test

import (
	"testing"

	"github.com/EvgeniiIvanov/algo/algorithms/graphs"
)

// cycleSpy — эмиттер-шпион: собирает события поиска циклов для проверок
// значимой последовательности (вход/проверка/выход/итог), не внутренностей.
type cycleSpy struct {
	events []graphs.CycleEvent
}

func (s *cycleSpy) Emit(ev graphs.CycleEvent) {
	s.events = append(s.events, ev)
}

// mustFindCycle — тихий режим: свидетель цикла без событий.
func mustFindCycle(t *testing.T, g *graphs.Graph) *graphs.CycleWitness {
	t.Helper()

	return g.FindCycle(nil)
}

// assertWitness — сверка свидетеля: nil при отсутствии цикла, иначе
// ожидаемые From/To в ориентации проверенного ребра.
func assertWitness(t *testing.T, w *graphs.CycleWitness, wantFrom, wantTo int) {
	t.Helper()

	if w == nil {
		t.Fatalf("свидетель = nil, ожидается ребро %d→%d", wantFrom, wantTo)
	}
	if w.From != wantFrom || w.To != wantTo {
		t.Fatalf("свидетель = {%d, %d}, ожидается {%d, %d}", w.From, w.To, wantFrom, wantTo)
	}
}

// assertNoCycle — отсутствие цикла — нормальный результат (nil witness).
func assertNoCycle(t *testing.T, w *graphs.CycleWitness) {
	t.Helper()

	if w != nil {
		t.Fatalf("ожидался nil witness (циклов нет), получено {%d, %d}", w.From, w.To)
	}
}

// TestFindCycleDirectedBackEdge — directed-цикл из нескольких рёбер:
// свидетель — обратное ребро в серую вершину, From — источник, To — назначение.
func TestFindCycleDirectedBackEdge(t *testing.T) {
	// 0→1→2→3→1: цикл 1→2→3→1, обратное ребро 3→1.
	g := mustEdges(t, 4, []graphs.Edge{
		{U: 0, V: 1},
		{U: 1, V: 2},
		{U: 2, V: 3},
		{U: 3, V: 1},
	}, true)

	assertWitness(t, mustFindCycle(t, g), 3, 1)
}

// TestFindCycleDirectedNoCycle — DAG без циклов: forward/cross-рёбра не цикл.
func TestFindCycleDirectedNoCycle(t *testing.T) {
	// 0→1, 0→2, 1→2 — все рёбра ведут «вперёд», обратных нет.
	g := mustEdges(t, 3, []graphs.Edge{
		{U: 0, V: 1},
		{U: 0, V: 2},
		{U: 1, V: 2},
	}, true)

	assertNoCycle(t, mustFindCycle(t, g))
}

// TestFindCycleUndirectedParentNotCycle — дерево: рёбра к родителю циклом
// не считаются.
func TestFindCycleUndirectedParentNotCycle(t *testing.T) {
	g := mustEdges(t, 3, []graphs.Edge{
		{U: 0, V: 1},
		{U: 1, V: 2},
	}, false)

	assertNoCycle(t, mustFindCycle(t, g))
}

// TestFindCycleUndirectedNonParentCycle — ребро к уже посещённой вершине,
// не являющейся родителем, — цикл.
func TestFindCycleUndirectedNonParentCycle(t *testing.T) {
	// Треугольник 0–1–2–0: DFS 0 → 1 → 2, ребро 2–0 ведёт к предку 0.
	g := mustEdges(t, 3, []graphs.Edge{
		{U: 0, V: 1},
		{U: 1, V: 2},
		{U: 0, V: 2},
	}, false)

	assertWitness(t, mustFindCycle(t, g), 2, 0)
}

// TestFindCycleSelfLoop — петля цикл в обоих режимах.
func TestFindCycleSelfLoop(t *testing.T) {
	for _, directed := range []bool{true, false} {
		g := mustEdges(t, 1, []graphs.Edge{{U: 0, V: 0}}, directed)
		assertWitness(t, mustFindCycle(t, g), 0, 0)
	}
}

// TestFindCycleLateComponent — цикл в компоненте, просматриваемой после
// первой при переборе корней по возрастанию: сканирование покрывает все
// компоненты, ранее просмотренные ацикличны.
func TestFindCycleLateComponent(t *testing.T) {
	edges := []graphs.Edge{
		// Ацикличная компонента {0, 1} — первая при переборе корней.
		{U: 0, V: 1},
		// Цикл 2→3→4→2 — компонента, просматриваемая после первой.
		{U: 2, V: 3},
		{U: 3, V: 4},
		{U: 4, V: 2},
	}
	for _, directed := range []bool{true, false} {
		g := mustEdges(t, 6, edges, directed)
		assertWitness(t, mustFindCycle(t, g), 4, 2)
	}
}

// TestFindCycleNoCycleDisconnected — несколько ацикличных компонент и
// изолированная вершина: все просмотрены, цикла нет.
func TestFindCycleNoCycleDisconnected(t *testing.T) {
	g := mustEdges(t, 5, []graphs.Edge{
		{U: 0, V: 1},
		{U: 2, V: 3},
	}, false)

	assertNoCycle(t, mustFindCycle(t, g))
}

// TestFindCycleEmptyGraph — пустой граф (0 вершин): циклов нет, единственное
// событие итога CycleNone.
func TestFindCycleEmptyGraph(t *testing.T) {
	g := mustEdges(t, 0, nil, true)
	spy := &cycleSpy{}

	assertNoCycle(t, g.FindCycle(spy))
	want := []graphs.CycleEvent{{Kind: graphs.CycleNone, V: -1, U: -1}}
	assertCycleEvents(t, spy.events, want)
}

// TestFindCycleDeterministicFirstWitness — остановка на первом
// детерминированном свидетеле: корни и соседи перебираются по возрастанию.
func TestFindCycleDeterministicFirstWitness(t *testing.T) {
	// Два независимых directed-цикла 0↔1 и 2↔3: корень 0 даёт свидетель 1→0
	// раньше, чем будет просмотрена компонента {2, 3}.
	g := mustEdges(t, 4, []graphs.Edge{
		{U: 0, V: 1},
		{U: 1, V: 0},
		{U: 2, V: 3},
		{U: 3, V: 2},
	}, true)

	assertWitness(t, mustFindCycle(t, g), 1, 0)

	// Внутри одной вершины соседи идут по возрастанию: из 0 первым
	// проверяется 1, цикл 1→0 находится до ребра 0→2.
	g2 := mustEdges(t, 3, []graphs.Edge{
		{U: 0, V: 1},
		{U: 1, V: 0},
		{U: 0, V: 2},
		{U: 2, V: 0},
	}, true)
	assertWitness(t, mustFindCycle(t, g2), 1, 0)
}

// TestFindCycleEmitterSequenceDirected — directed 3-цикл: значимая
// последовательность событий (цвета, проверки, свидетель).
func TestFindCycleEmitterSequenceDirected(t *testing.T) {
	g := mustEdges(t, 3, []graphs.Edge{
		{U: 0, V: 1},
		{U: 1, V: 2},
		{U: 2, V: 0},
	}, true)
	spy := &cycleSpy{}

	assertWitness(t, g.FindCycle(spy), 2, 0)

	want := []graphs.CycleEvent{
		{Kind: graphs.CycleEnter, V: 0, U: -1, Color: graphs.CycleColorGray},
		{Kind: graphs.CycleInspect, V: 0, U: 1, Color: graphs.CycleColorWhite, Back: false},
		{Kind: graphs.CycleEnter, V: 1, U: -1, Color: graphs.CycleColorGray},
		{Kind: graphs.CycleInspect, V: 1, U: 2, Color: graphs.CycleColorWhite, Back: false},
		{Kind: graphs.CycleEnter, V: 2, U: -1, Color: graphs.CycleColorGray},
		{Kind: graphs.CycleInspect, V: 2, U: 0, Color: graphs.CycleColorGray, Back: true},
		{Kind: graphs.CycleExit, V: 2, U: -1, Color: graphs.CycleColorBlack},
		{Kind: graphs.CycleExit, V: 1, U: -1, Color: graphs.CycleColorBlack},
		{Kind: graphs.CycleExit, V: 0, U: -1, Color: graphs.CycleColorBlack},
		{Kind: graphs.CycleFound, V: 2, U: 0, Color: graphs.CycleColorGray, Back: true},
	}
	assertCycleEvents(t, spy.events, want)
}

// TestFindCycleEmitterSequenceUndirected — undirected-треугольник: ребро
// к родителю проверяется без признака цикла, ребро к предку — цикл.
func TestFindCycleEmitterSequenceUndirected(t *testing.T) {
	g := mustEdges(t, 3, []graphs.Edge{
		{U: 0, V: 1},
		{U: 1, V: 2},
		{U: 0, V: 2},
	}, false)
	spy := &cycleSpy{}

	assertWitness(t, g.FindCycle(spy), 2, 0)

	want := []graphs.CycleEvent{
		{Kind: graphs.CycleEnter, V: 0, U: -1, Color: graphs.CycleColorBlack},
		{Kind: graphs.CycleInspect, V: 0, U: 1, Color: graphs.CycleColorWhite, Back: false},
		{Kind: graphs.CycleEnter, V: 1, U: -1, Color: graphs.CycleColorBlack},
		{Kind: graphs.CycleInspect, V: 1, U: 0, Color: graphs.CycleColorBlack, Back: false},
		{Kind: graphs.CycleInspect, V: 1, U: 2, Color: graphs.CycleColorWhite, Back: false},
		{Kind: graphs.CycleEnter, V: 2, U: -1, Color: graphs.CycleColorBlack},
		{Kind: graphs.CycleInspect, V: 2, U: 0, Color: graphs.CycleColorBlack, Back: true},
		{Kind: graphs.CycleExit, V: 2, U: -1, Color: graphs.CycleColorBlack},
		{Kind: graphs.CycleExit, V: 1, U: -1, Color: graphs.CycleColorBlack},
		{Kind: graphs.CycleExit, V: 0, U: -1, Color: graphs.CycleColorBlack},
		{Kind: graphs.CycleFound, V: 2, U: 0, Color: graphs.CycleColorBlack, Back: true},
	}
	assertCycleEvents(t, spy.events, want)
}

// TestFindCycleQuietAndEmitterAgree — quiet mode и режим наблюдения дают
// одинаковый свидетель; события заканчиваются ровно одним итогом.
func TestFindCycleQuietAndEmitterAgree(t *testing.T) {
	edges := []graphs.Edge{
		{U: 0, V: 1},
		{U: 1, V: 2},
		{U: 3, V: 4},
		{U: 4, V: 5},
		{U: 5, V: 3},
	}
	for _, directed := range []bool{true, false} {
		g := mustEdges(t, 6, edges, directed)
		quiet := g.FindCycle(nil)
		spy := &cycleSpy{}
		observed := g.FindCycle(spy)

		if quiet == nil || observed == nil {
			t.Fatalf("directed=%v: quiet=%v observed=%v, ожидался свидетель", directed, quiet, observed)
		}
		if *quiet != *observed {
			t.Fatalf("directed=%v: quiet %+v != observed %+v", directed, *quiet, *observed)
		}
		last := spy.events[len(spy.events)-1]
		if last.Kind != graphs.CycleFound && last.Kind != graphs.CycleNone {
			t.Fatalf("directed=%v: последнее событие %v, ожидался итог Found/None", directed, last.Kind)
		}
		found := 0
		for _, ev := range spy.events {
			if ev.Kind == graphs.CycleFound || ev.Kind == graphs.CycleNone {
				found++
			}
		}
		if found != 1 {
			t.Fatalf("directed=%v: итоговых событий %d, ожидается ровно одно", directed, found)
		}
	}
}

// TestFindCycleEventBound — поток событий укладывается в верхнюю границу
// 2V + 2E + 2 (одно итоговое событие входит в неё).
func TestFindCycleEventBound(t *testing.T) {
	// Directed DAG на 20 вершинах и 100 рёбрах: циклов нет, обход проходит
	// максимальное число проверок без ранней остановки.
	var edges []graphs.Edge
	for u := 0; u < 20 && len(edges) < 100; u++ {
		for v := u + 1; v < 20 && len(edges) < 100; v++ {
			edges = append(edges, graphs.Edge{U: u, V: v})
		}
	}
	if len(edges) != 100 {
		t.Fatalf("тест потерял смысл: рёбер %d вместо 100", len(edges))
	}
	g := mustEdges(t, 20, edges, true)
	spy := &cycleSpy{}

	assertNoCycle(t, g.FindCycle(spy))

	bound := 2*20 + 2*100 + 2
	if len(spy.events) > bound {
		t.Fatalf("событий %d выше верхней границы %d", len(spy.events), bound)
	}
}

// TestFindCycleEventBoundUndirected — undirected-граф на визуальном лимите
// (20 вершин, 100 уникальных рёбер): поток событий не превышает верхнюю
// границу 2V + 2E + 2 кадров. Плотный граф содержит цикл, и поиск
// останавливается на первом свидетеле, поэтому тест фиксирует именно
// контракт границы, а не полный проход по всем 2E элементам смежности.
func TestFindCycleEventBoundUndirected(t *testing.T) {
	var edges []graphs.Edge
	for u := 0; u < 20 && len(edges) < 100; u++ {
		for v := u + 1; v < 20 && len(edges) < 100; v++ {
			edges = append(edges, graphs.Edge{U: u, V: v})
		}
	}
	if len(edges) != 100 {
		t.Fatalf("тест потерял смысл: рёбер %d вместо 100", len(edges))
	}
	g := mustEdges(t, 20, edges, false)
	spy := &cycleSpy{}

	if g.FindCycle(spy) == nil {
		t.Fatalf("плотный undirected-граф должен содержать цикл")
	}

	bound := 2*20 + 2*100 + 2
	if len(spy.events) > bound {
		t.Fatalf("событий %d выше верхней границы %d", len(spy.events), bound)
	}
}

// TestFindCycleUndirectedTreeInspectsAllAdjacency — ацикличный undirected-
// граф (дерево): поиск не останавливается раньше времени и инспектирует все
// 2E элементов списка смежности — каждое ребро в обе стороны. Полный поток:
// 2V входов/выходов + 2E проверок + одно итоговое событие.
func TestFindCycleUndirectedTreeInspectsAllAdjacency(t *testing.T) {
	edges := make([]graphs.Edge, 0, 19)
	for v := 1; v < 20; v++ {
		edges = append(edges, graphs.Edge{U: v - 1, V: v})
	}
	g := mustEdges(t, 20, edges, false)
	spy := &cycleSpy{}

	assertNoCycle(t, g.FindCycle(spy))

	inspects := 0
	for _, ev := range spy.events {
		if ev.Kind == graphs.CycleInspect {
			inspects++
		}
	}
	if want := 2 * len(edges); inspects != want {
		t.Fatalf("проверок рёбер %d, ожидается 2E = %d", inspects, want)
	}
	if want := 2*20 + 2*len(edges) + 1; len(spy.events) != want {
		t.Fatalf("событий %d, ожидается 2V + 2E + 1 = %d", len(spy.events), want)
	}
}

// assertCycleEvents — сверка последовательности событий поиска циклов.
func assertCycleEvents(t *testing.T, got, want []graphs.CycleEvent) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("событий %d, ожидается %d:\nполучено: %+v\nожидалось: %+v", len(got), len(want), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("событие %d = %+v, ожидается %+v", i, got[i], want[i])
		}
	}
}
