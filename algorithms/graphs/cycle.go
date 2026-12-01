package graphs

import "github.com/EvgeniiIvanov/algo/algorithms"

// CycleKind — вид события поиска циклов: одно из действий шага.
type CycleKind int

const (
	// CycleEnter — вход в вершину: directed — вершина покрашена в серый
	// (gray) и лежит на текущем пути рекурсии; undirected — вершина
	// помечена visited (в кадрах — чёрная).
	CycleEnter CycleKind = iota
	// CycleExit — выход из вершины: все её рёбра разобраны; directed —
	// вершина покрашена в чёрный (black, завершена), undirected — снята
	// с пути рекурсии.
	CycleExit
	// CycleInspect — проверка элемента списка смежности: ребро v→u, где v —
	// текущая вершина (источник), u — проверяемый сосед (назначение).
	// Back=true — ребро цикличное: directed — обратное ребро (back edge)
	// в серую вершину; undirected — ребро к уже посещённой вершине, не
	// являющейся родителем. Color — цвет u до проверки.
	CycleInspect
	// CycleFound — найден цикл: V — источник свидетеля, U — назначение,
	// в той же ориентации, что и проверенное ребро события CycleInspect.
	CycleFound
	// CycleNone — циклов нет: V = U = -1; нормальный итог, не ошибка.
	CycleNone
)

// CycleColor — цвет вершины в событиях поиска циклов.
type CycleColor int

// CycleColor* — значения поля Color события CycleEvent.
const (
	CycleColorWhite CycleColor = iota // не посещена
	CycleColorGray                    // directed: на текущем пути рекурсии
	CycleColorBlack                   // directed: завершена; undirected: посещена
)

// CycleEvent — событие поиска циклов (ADR-0001). Смысл полей зависит от Kind:
//   - CycleEnter: V — вершина входа, Color — её цвет после входа;
//   - CycleExit: V — вершина выхода, Color — её цвет после выхода;
//   - CycleInspect: V — текущая вершина (источник ребра), U — проверяемый
//     сосед (назначение), Color — цвет U до проверки, Back — ребро цикличное;
//   - CycleFound: V — источник найденного цикличного ребра, U — его
//     назначение, Back=true, Color — цвет U на момент обнаружения;
//   - CycleNone: V = U = -1.
//
// Ориентация свидетеля едина во всех событиях: V — источник, U — назначение
// (ребро V→U). CycleFound не меняет направление относительно CycleInspect:
// итоговый свидетель указывает на то же фактическое ребро и в той же
// ориентации, что и проверка.
type CycleEvent struct {
	Kind  CycleKind
	V     int
	U     int
	Color CycleColor
	Back  bool
}

// CycleWitness — найденное цикличное ребро-свидетель в ориентации проверки:
// From — вершина, чей список смежности разбирался (источник), To — проверенный
// сосед (назначение). Directed: ребро From→To — обратное ребро (back edge)
// в серую вершину To. Undirected: ребро {From, To} ведёт в уже посещённую
// вершину To, не являющуюся родителем From. Петля: From == To. Те же вершины
// и та же ориентация у соответствующих событий CycleInspect и CycleFound
// (V=From, U=To).
type CycleWitness struct {
	From, To int
}

// FindCycle ищет первое цикличное ребро в графе и возвращает его свидетелем.
// Сканирование покрывает все компоненты: корни перебираются по возрастанию
// номеров вершин, поэтому цикл в компоненте, просматриваемой после первой,
// находится, если ранее просмотренные компоненты ацикличны. Directed —
// цветовая схема white/gray/black, свидетель — обратное ребро в серую
// вершину; undirected — visited+parent, ребро к родителю циклом не считается.
// Петля (self-loop) — цикл в обоих режимах. Остановка — на первом
// детерминированном свидетеле: соседи и корни перебираются по возрастанию
// номеров. nil — циклов нет; это нормальный результат, а не ошибка.
// Эмиттер опционален (ADR-0001): nil — тихий режим без событий.
func (g *Graph) FindCycle(emit algorithms.Emitter[CycleEvent]) *CycleWitness {
	if g.directed {
		return g.findCycleDirected(emit)
	}
	return g.findCycleUndirected(emit)
}

// findCycleDirected — поиск цикла в directed-графе: обход всех компонент
// по возрастанию корней, внутри — DFS с раскраской white/gray/black.
func (g *Graph) findCycleDirected(emit algorithms.Emitter[CycleEvent]) *CycleWitness {
	color := make([]CycleColor, g.n)
	for root := 0; root < g.n; root++ {
		if color[root] != CycleColorWhite {
			continue
		}
		if w := g.dfsCycleDirected(root, color, emit); w != nil {
			emitCycle(emit, CycleEvent{Kind: CycleFound, V: w.From, U: w.To, Color: CycleColorGray, Back: true})
			return w
		}
	}
	emitCycle(emit, CycleEvent{Kind: CycleNone, V: -1, U: -1})
	return nil
}

// dfsCycleDirected — рекурсивный шаг directed-поиска: покрасить вершину
// в серый, разобрать каждое ребро v→u и выйти, покрасив её в чёрный.
// Обратное ребро в серую вершину u — цикл: свидетель {From: v, To: u}.
func (g *Graph) dfsCycleDirected(v int, color []CycleColor, emit algorithms.Emitter[CycleEvent]) *CycleWitness {
	color[v] = CycleColorGray
	emitCycle(emit, CycleEvent{Kind: CycleEnter, V: v, U: -1, Color: CycleColorGray})

	for _, u := range g.adj[v] {
		back := color[u] == CycleColorGray
		emitCycle(emit, CycleEvent{Kind: CycleInspect, V: v, U: u, Color: color[u], Back: back})
		if back {
			color[v] = CycleColorBlack
			emitCycle(emit, CycleEvent{Kind: CycleExit, V: v, U: -1, Color: CycleColorBlack})
			return &CycleWitness{From: v, To: u}
		}
		if color[u] == CycleColorWhite {
			if w := g.dfsCycleDirected(u, color, emit); w != nil {
				color[v] = CycleColorBlack
				emitCycle(emit, CycleEvent{Kind: CycleExit, V: v, U: -1, Color: CycleColorBlack})
				return w
			}
		}
	}

	color[v] = CycleColorBlack
	emitCycle(emit, CycleEvent{Kind: CycleExit, V: v, U: -1, Color: CycleColorBlack})
	return nil
}

// findCycleUndirected — поиск цикла в undirected-графе: обход всех компонент
// по возрастанию корней, внутри — DFS с visited+parent.
func (g *Graph) findCycleUndirected(emit algorithms.Emitter[CycleEvent]) *CycleWitness {
	visited := make([]bool, g.n)
	parent := make([]int, g.n)
	for i := range parent {
		parent[i] = -1
	}
	for root := 0; root < g.n; root++ {
		if visited[root] {
			continue
		}
		if w := g.dfsCycleUndirected(root, parent, visited, emit); w != nil {
			emitCycle(emit, CycleEvent{Kind: CycleFound, V: w.From, U: w.To, Color: CycleColorBlack, Back: true})
			return w
		}
	}
	emitCycle(emit, CycleEvent{Kind: CycleNone, V: -1, U: -1})
	return nil
}

// dfsCycleUndirected — рекурсивный шаг undirected-поиска: пометить вершину
// visited, разобрать каждое ребро v→u и выйти. Ребро к родителю циклом не
// считается; ребро к уже посещённой вершине, не являющейся родителем, —
// цикл: свидетель {From: v, To: u}.
func (g *Graph) dfsCycleUndirected(v int, parent []int, visited []bool, emit algorithms.Emitter[CycleEvent]) *CycleWitness {
	visited[v] = true
	emitCycle(emit, CycleEvent{Kind: CycleEnter, V: v, U: -1, Color: CycleColorBlack})

	for _, u := range g.adj[v] {
		if u == parent[v] {
			// Ребро обратно к родителю — это дерево обхода, а не цикл.
			emitCycle(emit, CycleEvent{Kind: CycleInspect, V: v, U: u, Color: CycleColorBlack, Back: false})
			continue
		}
		if visited[u] {
			emitCycle(emit, CycleEvent{Kind: CycleInspect, V: v, U: u, Color: CycleColorBlack, Back: true})
			emitCycle(emit, CycleEvent{Kind: CycleExit, V: v, U: -1, Color: CycleColorBlack})
			return &CycleWitness{From: v, To: u}
		}
		emitCycle(emit, CycleEvent{Kind: CycleInspect, V: v, U: u, Color: CycleColorWhite, Back: false})
		parent[u] = v
		if w := g.dfsCycleUndirected(u, parent, visited, emit); w != nil {
			emitCycle(emit, CycleEvent{Kind: CycleExit, V: v, U: -1, Color: CycleColorBlack})
			return w
		}
	}

	emitCycle(emit, CycleEvent{Kind: CycleExit, V: v, U: -1, Color: CycleColorBlack})
	return nil
}

// emitCycle — стрельба событием, если эмиттер задан; nil-эмиттер — тихий
// режим без событий (ADR-0001).
func emitCycle(em algorithms.Emitter[CycleEvent], event CycleEvent) {
	if em == nil {
		return
	}
	em.Emit(event)
}
