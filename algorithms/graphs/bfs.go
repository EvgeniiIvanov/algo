package graphs

import "github.com/EvgeniiIvanov/algo/algorithms"

// BFSKind — вид события BFS: одно из трёх действий шага.
type BFSKind int

const (
	// BFSEnqueue — постановка вершины в очередь: отметка visited ставится
	// именно здесь, поэтому событие ровно одно на достижимую вершину,
	// включая старт (первое событие обхода).
	BFSEnqueue BFSKind = iota
	// BFSDequeue — извлечение вершины из очереди: она становится следующей
	// в порядке обхода; ровно одно событие на достижимую вершину.
	BFSDequeue
	// BFSInspect — проверка элемента списка смежности v→u (в том числе к
	// посещённому соседу и в петлю); ровно одно событие на элемент.
	BFSInspect
)

// BFSEvent — событие BFS (ADR-0001). Смысл полей зависит от Kind:
//   - BFSEnqueue: V — поставленная в очередь вершина, Dist — её расстояние
//     от старта, Visited — всегда true;
//   - BFSDequeue: V — извлечённая вершина, Dist — её расстояние,
//     Visited — всегда true;
//   - BFSInspect: V — вершина, чей список разбирается, U — проверяемый
//     сосед; Visited и Dist — состояние U до возможной постановки:
//     Visited=false (Dist=-1) значит, что сразу за проверкой следует
//     BFSEnqueue этой вершины, Visited=true — постановки не будет.
//
// U осмыслен только у BFSInspect; у Enqueue и Dequeue U = -1.
//
// Порядок событий: первым — BFSEnqueue старта; затем для каждой извлечённой
// вершины — BFSDequeue и по одному BFSInspect на элемент её списка смежности
// (соседи по возрастанию), открытие нового соседа даёт BFSEnqueue сразу за
// его проверкой. Итого не более одного Enqueue и одного Dequeue на
// достижимую вершину и не более одного Inspect на элемент списка — верхняя
// граница потока 2V + 2E событий (ADR-0001); событий достаточно для кадров
// очереди, visited и расстояний.
type BFSEvent struct {
	Kind    BFSKind
	V       int
	U       int
	Dist    int
	Visited bool
}

// BFSResult — результат одного запуска BFS: Order — порядок обхода
// достижимых вершин (порядок извлечения из очереди), Dist — расстояния от
// источника (-1 у недостижимых), Parent — предки в дереве обхода (-1 у
// источника и недостижимых). Индексы слайсов — номера вершин 0..n-1.
// source фиксирует источник именно этого запуска и проверяется в Path.
type BFSResult struct {
	Order  []int
	Dist   []int
	Parent []int

	source int
}

// BFS — обход в ширину поверх списка смежности от выбранной вершины:
// порядок обхода достижимых вершин, расстояния и предки (недостижимые в
// Order не входят, Dist=-1). Соседи перебираются по возрастанию номеров;
// вершина помечается visited при постановке в очередь, поэтому попадает
// в неё ровно один раз. Эмиттер опционален (ADR-0001): nil — тихий режим,
// с эмиттером — события BFSEnqueue/BFSDequeue/BFSInspect в порядке,
// описанном у BFSEvent. Несуществующий старт — ErrVertexNotFound.
func (g *Graph) BFS(start int, emit algorithms.Emitter[BFSEvent]) (*BFSResult, error) {
	if err := g.checkVertex(start); err != nil {
		return nil, err
	}

	visited := make([]bool, g.n)
	dist := make([]int, g.n)
	parent := make([]int, g.n)
	for i := range dist {
		dist[i] = -1
		parent[i] = -1
	}
	order := make([]int, 0, g.n)
	queue := make([]int, 0, g.n)

	visited[start] = true
	dist[start] = 0
	queue = append(queue, start)
	emitBFS(emit, BFSEvent{Kind: BFSEnqueue, V: start, U: -1, Dist: 0, Visited: true})

	for head := 0; head < len(queue); head++ {
		v := queue[head]
		order = append(order, v)
		emitBFS(emit, BFSEvent{Kind: BFSDequeue, V: v, U: -1, Dist: dist[v], Visited: true})
		for _, u := range g.adj[v] {
			// Проверка элемента списка — отдельное событие с состоянием U
			// до возможной постановки; открытие нового соседа даёт сразу
			// за проверкой отдельное событие постановки в очередь.
			emitBFS(emit, BFSEvent{Kind: BFSInspect, V: v, U: u, Dist: dist[u], Visited: visited[u]})
			if !visited[u] {
				visited[u] = true
				dist[u] = dist[v] + 1
				parent[u] = v
				queue = append(queue, u)
				emitBFS(emit, BFSEvent{Kind: BFSEnqueue, V: u, U: -1, Dist: dist[u], Visited: true})
			}
		}
	}

	return &BFSResult{
		Order:  order,
		Dist:   dist,
		Parent: parent,
		source: start,
	}, nil
}

// emitBFS — стрельба событием, если эмиттер задан; nil-эмиттер — тихий
// режим без событий (ADR-0001).
func emitBFS(em algorithms.Emitter[BFSEvent], event BFSEvent) {
	if em == nil {
		return
	}
	em.Emit(event)
}

// Path восстанавливает один кратчайший путь по предкам от источника именно
// этого результата BFS до target. Аргумент start обязан совпадать с
// источником запуска: для любого другого start — включая некорректные
// индексы и достижимые вершины, не являющиеся источником, — возвращается
// «пути нет» (nil, false). Некорректный индекс target и недостижимая цель —
// тоже «пути нет», без ошибки. Цель, равная источнику, даёт путь из одной
// вершины; длина пути равна Dist[target]+1 (граф невзвешенный).
func (r *BFSResult) Path(start, target int) ([]int, bool) {
	if r == nil || start != r.source {
		return nil, false
	}
	if target < 0 || target >= len(r.Dist) {
		return nil, false
	}
	if r.Dist[target] < 0 {
		return nil, false
	}
	// Цепочка предков от target гарантированно заканчивается в источнике
	// (Parent[source] = -1).
	path := make([]int, 0, r.Dist[target]+1)
	for v := target; v != -1; v = r.Parent[v] {
		path = append(path, v)
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return path, true
}
