package graphs

import (
	"math"

	"github.com/EvgeniiIvanov/algo/algorithms"
	"github.com/EvgeniiIvanov/algo/algorithms/structures"
)

// DijkstraEvent — маркер-интерфейс событий Дейкстры (sealed):
// вне пакета свои события реализовать нельзя.
//
// Событий достаточно, чтобы восстановить кадры без повторения алгоритма:
// DijkstraInit задаёт начальные расстояния и предков, DijkstraEdge несёт
// проверку ребра и результат релаксации, DijkstraPop с Stale=false отмечает
// обработанную вершину, а DijkstraPush/DijkstraPop содержат точный массив
// кучи после операции. События внутренних sift-шагов кучи в Дейкстре не
// эмитируются — они относятся к отдельной визуализации кучи.
type DijkstraEvent interface{ isDijkstraEvent() }

func (DijkstraInit) isDijkstraEvent() {}
func (DijkstraPush) isDijkstraEvent() {}
func (DijkstraPop) isDijkstraEvent()  {}
func (DijkstraEdge) isDijkstraEvent() {}

// DijkstraInit — начальное состояние запуска, испускается до первой
// вставки в кучу. Distance и Prev — копии массивов: у старта расстояние 0,
// у остальных вершин -1. Это база для восстановления кадров.
type DijkstraInit struct {
	Start    int
	Distance []int64
	Prev     []int
}

// DijkstraPush — запись Item добавлена в кучу. Queue — точный массив кучи
// после вставки (во внутреннем порядке кучи), включая новую запись.
type DijkstraPush struct {
	Item  structures.Item
	Queue []structures.Item
}

// DijkstraPop — запись Item извлечена из кучи. Queue — точный массив кучи
// после извлечения. Stale=true означает, что запись устарела (её приоритет
// уже не равен текущему расстоянию вершины или вершина уже обработана);
// соседи такой вершины не сканируются. При Stale=false вершина становится
// обработанной, и сразу за событием идёт проверка её рёбер.
type DijkstraPop struct {
	Item  structures.Item
	Stale bool
	Queue []structures.Item
}

// DijkstraEdge — проверка ребра U→V из обработанной вершины U вместе с
// результатом релаксации. Weight — вес ребра, DistU и DistV — расстояния до
// релаксации (-1 у недостижимой вершины), Cand — кандидат dist[U]+Weight.
// Relaxed=true означает строгое улучшение: расстояние V становится равным
// Cand, а предок V — вершине U. При Relaxed=false состояние не изменилось
// (Cand не меньше DistV). Одно событие на каждую проверенную запись списка
// смежности — без отдельного события исхода.
type DijkstraEdge struct {
	U, V    int
	Weight  int64
	DistU   int64
	DistV   int64
	Cand    int64
	Relaxed bool
}

// DijkstraResult — результат одного запуска Дейкстры. Dist — кратчайшие
// расстояния от источника (-1 у недостижимых), Prev — предки на кратчайших
// путях (-1 у источника и недостижимых). Индексы слайсов — номера вершин
// 0..n-1; source фиксирует источник именно этого запуска и проверяется в Path.
type DijkstraResult struct {
	Dist []int64
	Prev []int

	source int
}

// Path восстанавливает один кратчайший путь по предкам от источника именно
// этого запуска до target. Аргумент start обязан совпадать с источником
// запуска: для любого другого start возвращается «пути нет» (nil, false).
// Некорректный индекс target и недостижимая цель — тоже «пути нет», без
// ошибки. Цель, равная источнику, даёт путь из одной вершины.
func (r *DijkstraResult) Path(start, target int) ([]int, bool) {
	if r == nil || start != r.source {
		return nil, false
	}
	if target < 0 || target >= len(r.Dist) || r.Dist[target] < 0 {
		return nil, false
	}
	rev := make([]int, 0, 8)
	v := target
	for v != start {
		rev = append(rev, v)
		v = r.Prev[v]
		if v < 0 {
			return nil, false
		}
	}
	rev = append(rev, start)
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev, true
}

// Dijkstra запускает алгоритм от start и обрабатывает всю достижимую
// компоненту. Каждое ребро всего графа обязано иметь неотрицательный вес:
// отрицательное ребро в любой компоненте (включая недостижимую) даёт
// ErrNegativeWeight до первого алгоритмического события. В кучу кладётся
// пара (расстояние, вершина); при строгом улучшении добавляется новая пара,
// а старая остаётся и пропускается при извлечении. Несуществующий start —
// ErrVertexNotFound; переполнение int64 при сложении — ErrDistanceOverflow.
// Результат содержит расстояния и предков всей достижимой компоненты.
// Эмиттер опционален (ADR-0001): nil — тихий режим, без событий.
func (g *WeightedGraph) Dijkstra(start int, em algorithms.Emitter[DijkstraEvent]) (*DijkstraResult, error) {
	n := g.N()
	if start < 0 || start >= n {
		return nil, ErrVertexNotFound
	}
	if err := checkNoNegativeWeights(g); err != nil {
		return nil, err
	}

	dist := make([]int64, n)
	prev := make([]int, n)
	for i := range dist {
		dist[i] = -1
		prev[i] = -1
	}
	dist[start] = 0

	initDist := make([]int64, n)
	copy(initDist, dist)
	initPrev := make([]int, n)
	copy(initPrev, prev)
	emitDijkstra(em, DijkstraInit{Start: start, Distance: initDist, Prev: initPrev})

	processed := make([]bool, n)

	h := structures.NewMinHeap()
	pushAndEmitDijkstraItem(em, h, structures.Item{Priority: 0, Value: start})

	for !h.IsEmpty() {
		item, err := h.Pop()
		if err != nil {
			return nil, err
		}
		u := item.Value

		// Устаревшая запись: расстояние уже улучшилось (приоритет не
		// совпадает с текущим) или вершина обработана раньше. Её соседей
		// повторно не сканируем.
		if processed[u] || item.Priority != dist[u] {
			emitDijkstraPop(em, h, item, true)
			continue
		}
		processed[u] = true
		emitDijkstraPop(em, h, item, false)

		nbrs, weights, err := g.Neighbors(u)
		if err != nil {
			return nil, err
		}
		for i, v := range nbrs {
			w := weights[i]
			distU, distV := dist[u], dist[v]

			// Отрицательные веса уже отклонены, поэтому distU >= 0 и
			// проверка distU > MaxInt64-w ловит переполнение до сложения.
			if distU > math.MaxInt64-w {
				return nil, ErrDistanceOverflow
			}
			cand := distU + w

			// Строгое улучшение: при равенстве кандидата предок не меняется.
			relaxed := distV < 0 || cand < distV
			if relaxed {
				dist[v] = cand
				prev[v] = u
			}
			emitDijkstra(em, DijkstraEdge{
				U: u, V: v, Weight: w,
				DistU: distU, DistV: distV,
				Cand: cand, Relaxed: relaxed,
			})
			if relaxed {
				pushAndEmitDijkstraItem(em, h, structures.Item{Priority: cand, Value: v})
			}
		}
	}

	return &DijkstraResult{Dist: dist, Prev: prev, source: start}, nil
}

// pushAndEmitDijkstraItem добавляет запись в кучу и, если эмиттер задан,
// сразу испускает DijkstraPush с точным массивом кучи после вставки. Имя
// helper'а явно фиксирует обе обязанности: изменение кучи и событие.
func pushAndEmitDijkstraItem(em algorithms.Emitter[DijkstraEvent], h *structures.MinHeap, item structures.Item) {
	h.Push(item)
	if em == nil {
		return
	}
	em.Emit(DijkstraPush{Item: item, Queue: h.Items()})
}

// emitDijkstraPop испускает DijkstraPop с точным массивом кучи после
// извлечения; nil-эмиттер не создаёт снимок.
func emitDijkstraPop(em algorithms.Emitter[DijkstraEvent], h *structures.MinHeap, item structures.Item, stale bool) {
	if em == nil {
		return
	}
	em.Emit(DijkstraPop{Item: item, Stale: stale, Queue: h.Items()})
}

// checkNoNegativeWeights проверяет все записи взвешенного списка смежности,
// поэтому отрицательное ребро в недостижимой компоненте тоже отклоняется.
func checkNoNegativeWeights(g *WeightedGraph) error {
	for _, entries := range g.adj {
		for _, e := range entries {
			if e.weight < 0 {
				return ErrNegativeWeight
			}
		}
	}
	return nil
}

// emitDijkstra стреляет событием, если эмиттер задан; nil-эмиттер — тихий
// режим без событий (ADR-0001).
func emitDijkstra(em algorithms.Emitter[DijkstraEvent], ev DijkstraEvent) {
	if em == nil {
		return
	}
	em.Emit(ev)
}
