// Frame Renderer графа: события DFS и BFS → кадры kind="graph"
// (ADR-0001 + ADR-0002). Каждый кадр — полный самодостаточный снимок:
// вся топология (вершины 0..n-1, рёбра, флаг directed), оба представления
// (список и матрица смежности), круговая раскладка вершин, активная вершина,
// состояние режима (dfs — путь рекурсии; bfs — очередь, расстояния, путь),
// посещённые вершины с порядком, проверяемое ребро и пояснение на русском.
// Рендерер не заглядывает во внутренности Graph: топология собирается из
// входа и публичного API, состояние хода восстанавливается из событий.
package render

import (
	"fmt"
	"math"
	"strings"

	"github.com/EvgeniiIvanov/algo/algorithms/graphs"
	"github.com/EvgeniiIvanov/algo/visual/frame"
)

// Режимы маршрута /api/run/graph — общие для маршрута, снимка и фронтенда.
// Реализованы dfs и bfs; cycles — тикет 48 (пока только пустой граф).
const (
	GraphModeDFS    = "dfs"
	GraphModeBFS    = "bfs"
	GraphModeCycles = "cycles"
)

// Состояние проверки ребра в кадре обхода — закрытое множество: сосед не
// посещён (dfs — рекурсивный спуск, bfs — постановка в очередь следующим
// событием) или уже посещён (ребро пропускается).
const (
	GraphEdgeDiscover = "discover"
	GraphEdgeSkip     = "skip"
)

// GraphVertexData — одна вершина снимка: идентификатор 0..n-1 и
// детерминированная позиция на единичной окружности (круговая раскладка).
type GraphVertexData struct {
	ID int     `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
}

// GraphEdgeData — одно ребро снимка в пользовательской записи: пара вершин
// в направлении ввода (undirected-ребро перечислено один раз).
type GraphEdgeData struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// GraphVisit — уже посещённая вершина с её номером в порядке обхода (с 1).
// В bfs отметка ставится при постановке в очередь; FIFO даёт тот же
// порядок, что и извлечение, — номер совпадает с порядком обхода.
type GraphVisit struct {
	Vertex   int `json:"vertex"`
	Position int `json:"position"`
}

// GraphEdgeCheck — проверяемое ребро шага: движение v→u и его исход
// (закрытое множество GraphEdge*).
type GraphEdgeCheck struct {
	From  int    `json:"from"`
	To    int    `json:"to"`
	State string `json:"state"`
}

// GraphSnapshot — снимок графа в кадре kind="graph". Самодостаточен
// (ADR-0002): полная топология и оба представления копируются в каждый
// кадр; преподаваемое состояние — активная вершина, состояние режима
// (путь рекурсии dfs / очередь и расстояния bfs), посещённые вершины
// и проверяемое ребро.
type GraphSnapshot struct {
	Mode          string            `json:"mode"`          // режим маршрута: "dfs", "bfs" или "cycles"
	Directed      bool              `json:"directed"`      // ориентированный ли граф
	Start         int               `json:"start"`         // стартовая вершина
	Target        int               `json:"target"`        // целевая вершина bfs; -1 — цели нет (в том числе весь dfs/cycles)
	Vertices      []GraphVertexData `json:"vertices"`      // все вершины с круговой раскладкой; не nil: пустой граф — []
	Edges         []GraphEdgeData   `json:"edges"`         // рёбра в направлении ввода; не nil: без рёбер — []
	AdjacencyList [][]int           `json:"adjacencyList"` // список смежности: соседи по возрастанию; не nil
	Matrix        [][]int           `json:"matrix"`        // матрица смежности V×V; не nil
	Active        int               `json:"active"`        // активная вершина шага; -1 — стартовый кадр
	Path          []int             `json:"path"`          // путь режима: рекурсии в dfs, восстановленный кратчайший путь в bfs; не nil
	Queue         []int             `json:"queue"`         // очередь BFS в порядке FIFO; не nil; в dfs/cycles — []
	Dist          []int             `json:"dist"`          // расстояния BFS по вершинам (-1 — не достигнута); в dfs/cycles — []
	Visited       []GraphVisit      `json:"visited"`       // посещённые вершины с порядковыми номерами, с 1; не nil
	EdgeCheck     *GraphEdgeCheck   `json:"edgeCheck"`     // ребро шага; nil — шаг без проверки ребра: JSON null
	Operation     string            `json:"operation"`     // имя шага ("вход в 0", "ребро 0→1"); пусто — стартовый кадр
	Result        string            `json:"result"`        // итог Run (bfs: путь/«пути нет»; cycles: «циклов нет»); пусто — у шага нет итога
}

// GraphDFSRun — Frame Renderer рекурсивного DFS: строит граф из входа
// (вершин, рёбер, режима) и прогоняет DFS от старта в режиме наблюдения
// (ADR-0001), на каждое событие отдавая кадр в emit: исходный кадр, далее
// по кадру на вход в вершину, проверку ребра и выход. Валидация входа и
// лимитов живёт в маршруте — до Run недопустимого входа остаться не может;
// ошибка здесь — защитный fallback (отклонение библиотеки).
func GraphDFSRun(n int, edges []graphs.Edge, directed bool, start int, emit func(frame.Frame)) error {
	g, err := graphs.NewFromEdges(n, edges, directed)
	if err != nil {
		return fmt.Errorf("построение графа: %w", err)
	}

	r := &graphFrames{
		mode:       GraphModeDFS,
		directed:   directed,
		start:      start,
		target:     -1,
		vertices:   graphCircleLayout(n),
		edges:      graphEdgeList(edges),
		adj:        graphAdjacencyList(g),
		matrix:     g.ToAdjMatrix(),
		visitedSet: map[int]bool{},
		emit:       emit,
	}
	r.startFrame()
	if _, err := g.DFS(start, graphEmitter{r}); err != nil {
		return fmt.Errorf("запуск DFS: %w", err)
	}
	return nil
}

// GraphDFSFrames — все кадры DFS сразу (удобно для тестов).
func GraphDFSFrames(n int, edges []graphs.Edge, directed bool, start int) ([]frame.Frame, error) {
	var frames []frame.Frame
	if err := GraphDFSRun(n, edges, directed, start, func(f frame.Frame) { frames = append(frames, f) }); err != nil {
		return nil, err
	}
	return frames, nil
}

// GraphBFSRun — Frame Renderer BFS: строит граф из входа и прогоняет BFS
// от старта в режиме наблюдения (ADR-0001): исходный кадр, по кадру на
// постановку в очередь, извлечение и проверку ребра, финальный кадр с
// итогом. target >= 0 добавляет восстановление кратчайшего пути в финале
// (недостижимая цель — итог «пути нет», не ошибка); target = -1 — цели нет.
// Валидация входа и лимитов живёт в маршруте; ошибка здесь — защитный
// fallback (отклонение библиотеки).
func GraphBFSRun(n int, edges []graphs.Edge, directed bool, start, target int, emit func(frame.Frame)) error {
	g, err := graphs.NewFromEdges(n, edges, directed)
	if err != nil {
		return fmt.Errorf("построение графа: %w", err)
	}

	dist := make([]int, n)
	for i := range dist {
		dist[i] = -1
	}
	r := &graphFrames{
		mode:       GraphModeBFS,
		directed:   directed,
		start:      start,
		target:     target,
		vertices:   graphCircleLayout(n),
		edges:      graphEdgeList(edges),
		adj:        graphAdjacencyList(g),
		matrix:     g.ToAdjMatrix(),
		dist:       dist,
		visitedSet: map[int]bool{},
		emit:       emit,
	}
	r.startFrame()
	res, err := g.BFS(start, graphBFSEmitter{r})
	if err != nil {
		return fmt.Errorf("запуск BFS: %w", err)
	}
	r.bfsResultFrame(res)
	return nil
}

// GraphBFSFrames — все кадры BFS сразу (удобно для тестов).
func GraphBFSFrames(n int, edges []graphs.Edge, directed bool, start, target int) ([]frame.Frame, error) {
	var frames []frame.Frame
	if err := GraphBFSRun(n, edges, directed, start, target, func(f frame.Frame) { frames = append(frames, f) }); err != nil {
		return nil, err
	}
	return frames, nil
}

// GraphCyclesEmptyRun — Run режима cycles на пустом графе (0 вершин):
// сканировать нечего — единственный кадр с итогом «циклов нет» (спека:
// cycles на пустом графе — валидный результат, а не ошибка входа).
// Стартовой вершины нет, поэтому снимок несёт start = -1. Непустой режим
// cycles — тикет 48: его вход маршрут отклоняет до Run.
func GraphCyclesEmptyRun(directed bool, emit func(frame.Frame)) {
	r := &graphFrames{
		mode:       GraphModeCycles,
		directed:   directed,
		start:      -1,
		target:     -1,
		vertices:   graphCircleLayout(0),
		edges:      graphEdgeList(nil),
		adj:        [][]int{},
		matrix:     [][]int{},
		active:     -1,
		visitedSet: map[int]bool{},
		emit:       emit,
	}
	r.result = "циклов нет"
	r.frame(nil, "", "На пустом графе циклов нет: вершин и рёбер нет — циклу негде возникнуть.")
}

// graphCircleLayout — детерминированная круговая раскладка: вершина 0
// наверху, остальные по часовой стрелке; координаты — единичная
// окружность с центром (0, 0), фронтенд масштабирует их в контейнер.
func graphCircleLayout(n int) []GraphVertexData {
	vs := make([]GraphVertexData, n)
	for i := 0; i < n; i++ {
		angle := -math.Pi/2 + 2*math.Pi*float64(i)/float64(n)
		vs[i] = GraphVertexData{ID: i, X: math.Cos(angle), Y: math.Sin(angle)}
	}
	return vs
}

// graphEdgeList — рёбра снимка в направлении ввода; не nil при пустом входе.
func graphEdgeList(edges []graphs.Edge) []GraphEdgeData {
	out := make([]GraphEdgeData, 0, len(edges))
	for _, e := range edges {
		out = append(out, GraphEdgeData{From: e.U, To: e.V})
	}
	return out
}

// graphAdjacencyList — список смежности снимка через публичный API Graph:
// копии списков соседей в порядке возрастания номеров вершин.
func graphAdjacencyList(g *graphs.Graph) [][]int {
	list := make([][]int, g.N())
	for v := 0; v < g.N(); v++ {
		// Ошибки нет: v перебирается в диапазоне 0..N-1; nil-списка
		// изолированной вершины не остаётся — кадр копирует списки
		// через graphCopyList, где пустой список — [].
		list[v], _ = g.Neighbors(v)
	}
	return list
}

// graphFrames — накапливает состояние между событиями (путь рекурсии,
// очередь и расстояния BFS, посещённые вершины, активная вершина) и
// строит кадры.
type graphFrames struct {
	mode       string            // режим маршрута для снимка
	directed   bool              // режим графа для снимка и пояснений
	start      int               // стартовая вершина
	target     int               // целевая вершина bfs; -1 — цели нет
	vertices   []GraphVertexData // круговая раскладка, собрана один раз
	edges      []GraphEdgeData   // рёбра ввода, собраны один раз
	adj        [][]int           // список смежности, собран один раз
	matrix     [][]int           // матрица смежности, собрана один раз
	active     int               // активная вершина; -1 — стартовый кадр
	path       []int             // путь режима: рекурсии (dfs) или кратчайший (bfs)
	queue      []int             // очередь BFS в порядке FIFO
	dist       []int             // расстояния BFS по вершинам; -1 — не достигнута
	order      []int             // порядок извлечения из очереди (BFS)
	visited    []GraphVisit      // посещённые вершины с порядком
	visitedSet map[int]bool      // visited для классификации рёбер
	result     string            // итог Run (bfs/cycles); пусто — у шага нет итога
	step       int
	emit       func(frame.Frame)
}

// graphEmitter — адаптер algorithms.Emitter[graphs.DFSEvent] к сборщику
// кадров: одно событие → одно изменение состояния и один кадр (ADR-0002).
type graphEmitter struct{ r *graphFrames }

func (e graphEmitter) Emit(ev graphs.DFSEvent) {
	r := e.r
	switch ev.Kind {
	case graphs.DFSEnter:
		r.enter(ev.V)
	case graphs.DFSEdge:
		r.edge(ev.V, ev.U)
	case graphs.DFSExit:
		r.exit(ev.V)
	}
}

// enter — вход в вершину: отметка visited, место в порядке посещения,
// удлинение пути рекурсии.
func (r *graphFrames) enter(v int) {
	r.active = v
	r.visitedSet[v] = true
	r.visited = append(r.visited, GraphVisit{Vertex: v, Position: len(r.visited) + 1})
	r.path = append(r.path, v)
	r.frame(nil, fmt.Sprintf("вход в %d", v), fmt.Sprintf("Входим в вершину %d — посещение №%d. Путь рекурсии: %s.",
		v, len(r.visited), r.pathString()))
}

// edge — проверка ребра v→u: сосед не посещён (спуск) или уже посещён
// (пропуск). Активная вершина не меняется — спуск случится следующим
// событием входа.
func (r *graphFrames) edge(v, u int) {
	state := GraphEdgeSkip
	explanation := fmt.Sprintf("Проверяем ребро %d→%d: вершина %d уже посещена — пропускаем ребро.", v, u, u)
	if !r.visitedSet[u] {
		state = GraphEdgeDiscover
		explanation = fmt.Sprintf("Проверяем ребро %d→%d: вершина %d ещё не посещена — углубляемся в неё.", v, u, u)
	}
	r.frame(&GraphEdgeCheck{From: v, To: u, State: state}, fmt.Sprintf("ребро %d→%d", v, u), explanation)
}

// exit — выход из вершины: все её рёбра разобраны, путь рекурсии
// укорачивается, активной становится вершина возврата.
func (r *graphFrames) exit(v int) {
	r.path = r.path[:len(r.path)-1]
	if len(r.path) > 0 {
		r.active = r.path[len(r.path)-1]
		r.frame(nil, fmt.Sprintf("выход из %d", v), fmt.Sprintf("Выходим из вершины %d: все её рёбра разобраны — возврат в вершину %d, путь рекурсии: %s.",
			v, r.active, r.pathString()))
		return
	}
	r.active = -1
	r.frame(nil, fmt.Sprintf("выход из %d", v), fmt.Sprintf("Выходим из вершины %d: все её рёбра разобраны — обход этой ветки завершён, путь рекурсии пуст.", v))
}

// graphBFSEmitter — адаптер algorithms.Emitter[graphs.BFSEvent] к сборщику
// кадров: одно событие → одно изменение состояния и один кадр (ADR-0002).
type graphBFSEmitter struct{ r *graphFrames }

func (e graphBFSEmitter) Emit(ev graphs.BFSEvent) {
	r := e.r
	switch ev.Kind {
	case graphs.BFSEnqueue:
		r.enqueue(ev.V, ev.Dist)
	case graphs.BFSDequeue:
		r.dequeue(ev.V)
	case graphs.BFSInspect:
		r.inspect(ev.V, ev.U, ev.Visited)
	}
}

// enqueue — постановка в очередь: отметка visited ставится именно здесь
// (порядковый номер — место в обходе, FIFO сохранит его при извлечении),
// фиксируется расстояние. Активная вершина не меняется.
func (r *graphFrames) enqueue(v, dist int) {
	r.dist[v] = dist
	r.visitedSet[v] = true
	r.visited = append(r.visited, GraphVisit{Vertex: v, Position: len(r.visited) + 1})
	r.queue = append(r.queue, v)
	r.frame(nil, fmt.Sprintf("в очередь %d", v), fmt.Sprintf("Ставим вершину %d в очередь и сразу помечаем visited: расстояние от старта %d. Отметка при постановке гарантирует ровно одну постановку на вершину. Очередь: %s.",
		v, dist, r.queueString()))
}

// dequeue — извлечение из очереди: вершина становится активной и следующей
// в порядке обхода, очередь укорачивается с головы.
func (r *graphFrames) dequeue(v int) {
	r.queue = r.queue[1:]
	r.active = v
	r.order = append(r.order, v)
	r.frame(nil, fmt.Sprintf("извлечение %d", v), fmt.Sprintf("Извлекаем вершину %d из очереди — посещение №%d, расстояние %d. Разбираем её соседей по возрастанию номеров. Очередь: %s.",
		v, len(r.order), r.dist[v], r.queueString()))
}

// inspect — проверка ребра v→u: сосед не посещён (постановка в очередь
// следующим событием) или уже посещён (пропуск).
func (r *graphFrames) inspect(v, u int, visitedU bool) {
	state := GraphEdgeSkip
	explanation := fmt.Sprintf("Проверяем ребро %d→%d: вершина %d уже посещена — пропускаем ребро.", v, u, u)
	if !visitedU {
		state = GraphEdgeDiscover
		explanation = fmt.Sprintf("Проверяем ребро %d→%d: вершина %d ещё не посещена — поставим её в очередь с расстоянием %d.", v, u, u, r.dist[v]+1)
	}
	r.frame(&GraphEdgeCheck{From: v, To: u, State: state}, fmt.Sprintf("ребро %d→%d", v, u), explanation)
}

// bfsResultFrame — финальный кадр BFS: очередь пуста, ход завершён.
// С заданной целью восстанавливает кратчайший путь по предкам (недостижимая
// цель — нормальный итог «пути нет»); без цели итог — порядок и расстояния.
func (r *graphFrames) bfsResultFrame(res *graphs.BFSResult) {
	r.active = -1
	operation := "итог"
	var explanation string
	if r.target >= 0 {
		if path, ok := res.Path(r.start, r.target); ok {
			r.path = path
			operation = "кратчайший путь"
			r.result = fmt.Sprintf("кратчайший путь до %d: %s (длина %d)", r.target, r.pathString(), len(path)-1)
			explanation = fmt.Sprintf("Обход завершён. Восстанавливаем кратчайший путь до вершины %d по предкам: %s. Длина пути %d равна расстоянию BFS — граф невзвешенный.",
				r.target, r.pathString(), len(path)-1)
		} else {
			r.result = fmt.Sprintf("пути нет: вершина %d недостижима из %d", r.target, r.start)
			explanation = fmt.Sprintf("Обход завершён: вершина %d недостижима из старта %d (расстояние -1) — пути нет. Это нормальный результат, а не ошибка.",
				r.target, r.start)
		}
	} else {
		r.result = fmt.Sprintf("обход завершён: достигнуто %d вершин", len(res.Order))
		explanation = fmt.Sprintf("Очередь пуста — обход завершён. Порядок обхода: %s. Расстояния от старта: %s.",
			r.pathStringOf(r.order), graphDistString(r.dist))
	}
	r.frame(nil, operation, explanation)
}

// startFrame — исходный кадр Run: полный снимок графа без хода алгоритма.
func (r *graphFrames) startFrame() {
	r.active = -1
	if r.mode == GraphModeBFS {
		targetNote := ""
		if r.target >= 0 {
			targetNote = fmt.Sprintf(" Цель — вершина %d.", r.target)
		}
		r.frame(nil, "", fmt.Sprintf("BFS на %s графе: вершин %d, рёбер %d. Старт — вершина %d; соседи перебираются по возрастанию номеров.%s",
			graphDirectedLabel(r.directed), len(r.vertices), len(r.edges), r.start, targetNote))
		return
	}
	r.frame(nil, "", fmt.Sprintf("Рекурсивный DFS на %s графе: вершин %d, рёбер %d. Старт — вершина %d; соседи перебираются по возрастанию номеров.",
		graphDirectedLabel(r.directed), len(r.vertices), len(r.edges), r.start))
}

// pathString — путь режима в живой форме: «0 → 2 → 5».
func (r *graphFrames) pathString() string {
	return r.pathStringOf(r.path)
}

// pathStringOf — последовательность вершин в живой форме: «0 → 2 → 5».
func (r *graphFrames) pathStringOf(vs []int) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = fmt.Sprintf("%d", v)
	}
	return strings.Join(parts, " → ")
}

// queueString — очередь BFS для пояснений; пустая очередь — «пуста».
func (r *graphFrames) queueString() string {
	if len(r.queue) == 0 {
		return "пуста"
	}
	return r.pathStringOf(r.queue)
}

// graphDistString — расстояния по вершинам для пояснений: «0:0, 1:1, 2:-1».
func graphDistString(dist []int) string {
	parts := make([]string, len(dist))
	for v, d := range dist {
		parts[v] = fmt.Sprintf("%d:%d", v, d)
	}
	return strings.Join(parts, ", ")
}

// graphDirectedLabel — режим графа для пояснений.
func graphDirectedLabel(directed bool) string {
	if directed {
		return "ориентированном"
	}
	return "неориентированном"
}

// frame собирает самодостаточный кадр (ADR-0002): полная топология +
// оба представления + состояние хода. Шаги нумеруются с 1: исходный кадр,
// затем по кадру на каждое событие.
func (r *graphFrames) frame(edgeCheck *GraphEdgeCheck, operation, explanation string) {
	if r.emit == nil {
		return
	}
	r.step++
	r.emit(frame.Frame{
		Step:        r.step,
		Kind:        frame.KindGraph,
		Explanation: explanation,
		Data: GraphSnapshot{
			Mode:          r.mode,
			Directed:      r.directed,
			Start:         r.start,
			Target:        r.target,
			Vertices:      append([]GraphVertexData{}, r.vertices...), // не nil: пустой граф — []
			Edges:         append([]GraphEdgeData{}, r.edges...),      // не nil: без рёбер — []
			AdjacencyList: graphCopyList(r.adj),                       // глубокая копия, не nil
			Matrix:        graphCopyList(r.matrix),                    // глубокая копия, не nil
			Active:        r.active,
			Path:          append([]int{}, r.path...),           // не nil: пустой путь — []
			Queue:         append([]int{}, r.queue...),          // не nil: пустая очередь — []
			Dist:          append([]int{}, r.dist...),           // не nil: в dfs/cycles — []
			Visited:       append([]GraphVisit{}, r.visited...), // не nil: пустой список — []
			EdgeCheck:     edgeCheck,
			Operation:     operation,
			Result:        r.result,
		},
	})
}

// graphCopyList — глубокая копия матрицы/списка списков; не nil.
func graphCopyList(src [][]int) [][]int {
	out := make([][]int, len(src))
	for i, row := range src {
		out[i] = append([]int{}, row...)
	}
	return out
}
