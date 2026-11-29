package graphs

import "github.com/EvgeniiIvanov/algo/algorithms"

// DFSKind — вид события рекурсивного DFS: одно из трёх действий шага.
type DFSKind int

const (
	// DFSEnter — вход в вершину: вершина помечена visited, добавлена в
	// порядок посещения и в текущий путь рекурсии.
	DFSEnter DFSKind = iota
	// DFSEdge — проверка элемента списка смежности: движение по ребру
	// v→u (в том числе к уже посещённому соседу и в петлю).
	DFSEdge
	// DFSExit — выход из вершины (finish): все её рёбра разобраны,
	// вершина снимается с пути рекурсии.
	DFSExit
)

// DFSEvent — событие рекурсивного DFS (ADR-0001). V — вершина действия;
// U осмыслен только у DFSEdge — сосед, к которому движение по ребру.
// Событий достаточно, чтобы восстановить кадры: последовательность Enter/
// Exit даёт путь рекурсии и состояние visited, Edge — проверяемое ребро.
type DFSEvent struct {
	Kind DFSKind
	V    int
	U    int
}

// DFS — рекурсивный обход в глубину поверх списка смежности: старт от
// выбранной вершины, возвращает порядок посещения достижимых вершин
// (недостижимые не входят). Соседи перебираются в порядке возрастания
// номеров — список смежности хранится упорядоченным. Эмиттер опционален
// (ADR-0001): nil — тихий режим без событий, с эмиттером — по событию
// на вход в вершину, проверку элемента списка смежности и выход.
// Несуществующая стартовая вершина — ErrVertexNotFound.
func (g *Graph) DFS(start int, emit algorithms.Emitter[DFSEvent]) ([]int, error) {
	if err := g.checkVertex(start); err != nil {
		return nil, err
	}
	visited := make([]bool, g.n)
	order := make([]int, 0, g.n)
	g.dfsVisit(start, visited, &order, emit)
	return order, nil
}

// dfsVisit — рекурсивный шаг обхода: пометить, войти, разобрать каждое
// ребро к соседу (спуск в непосещённого), выйти.
func (g *Graph) dfsVisit(v int, visited []bool, order *[]int, emit algorithms.Emitter[DFSEvent]) {
	visited[v] = true
	emitDFS(emit, DFSEvent{Kind: DFSEnter, V: v})
	*order = append(*order, v)

	for _, u := range g.adj[v] {
		emitDFS(emit, DFSEvent{Kind: DFSEdge, V: v, U: u})
		if !visited[u] {
			g.dfsVisit(u, visited, order, emit)
		}
	}

	emitDFS(emit, DFSEvent{Kind: DFSExit, V: v})
}

// emitDFS — стрельба событием, если эмиттер задан; nil-эмиттер — тихий
// режим без событий (ADR-0001).
func emitDFS(em algorithms.Emitter[DFSEvent], event DFSEvent) {
	if em == nil {
		return
	}
	em.Emit(event)
}
