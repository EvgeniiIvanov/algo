// Frame Renderer Дейкстры: типизированные события алгоритма → кадры
// kind="dijkstra" (ADR-0001 + ADR-0002). Каждый кадр — полный
// самодостаточный снимок: взвешенная топология (вершины, рёбра с весами,
// список смежности), детерминированная круговая раскладка, расстояния,
// предки, порядок обработанных вершин, активная вершина/ребро и исход
// релаксации, актуальная/устаревшая запись кучи, очередь приоритетов как
// массив пар (distance, vertex), путь и пояснение на русском.
//
// Рендерер не повторяет алгоритм: расстояния и предки восстанавливаются из
// событий DijkstraInit/DijkstraEdge, содержимое кучи приходит готовым в
// DijkstraPush/DijkstraPop, а порядок обработки — из не устаревших
// извлечений. Собственное начальное состояние (dist[start] = 0) строит
// исходный кадр до первого события.
package render

import (
	"fmt"
	"math"
	"strings"

	"github.com/EvgeniiIvanov/algo/algorithms/graphs"
	"github.com/EvgeniiIvanov/algo/algorithms/structures"
	"github.com/EvgeniiIvanov/algo/visual/frame"
)

// DijkstraVertexData — вершина снимка: идентификатор 0..n-1 и
// детерминированная позиция на единичной окружности (круговая раскладка).
type DijkstraVertexData struct {
	ID int     `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
}

// DijkstraEdgeData — взвешенное ребро снимка в направлении ввода
// (undirected-ребро перечислено один раз).
type DijkstraEdgeData struct {
	From   int   `json:"from"`
	To     int   `json:"to"`
	Weight int64 `json:"weight"`
}

// DijkstraAdjEntry — запись взвешенного списка смежности: сосед и вес ребра.
type DijkstraAdjEntry struct {
	Vertex int   `json:"vertex"`
	Weight int64 `json:"weight"`
}

// DijkstraHeapEntry — запись очереди приоритетов: расстояние и вершина.
type DijkstraHeapEntry struct {
	Distance int64 `json:"distance"`
	Vertex   int   `json:"vertex"`
}

// DijkstraEntryData — актуальная/устаревшая запись кучи шага. Устаревшая
// запись — это извлечённая пара, приоритет которой уже не совпадает с
// текущим расстоянием вершины или вершина обработана раньше; её соседи не
// сканируются. У записи шага вставки Stale всегда false.
type DijkstraEntryData struct {
	Distance int64 `json:"distance"`
	Vertex   int   `json:"vertex"`
	Stale    bool  `json:"stale"`
}

// DijkstraEdgeCheck — проверяемое ребро шага и исход его релаксации:
// кандидат DistU+Weight и признак строгого улучшения. Relaxed=true означает,
// что расстояние и предок вершины To обновлены.
type DijkstraEdgeCheck struct {
	From      int   `json:"from"`
	To        int   `json:"to"`
	Weight    int64 `json:"weight"`
	Candidate int64 `json:"candidate"`
	Relaxed   bool  `json:"relaxed"`
}

// DijkstraSnapshot — снимок взвешенного графа и хода Дейкстры в кадре
// kind="dijkstra". Самодостаточен (ADR-0002): топология и состояние шага
// копируются в каждый кадр, клиент ничего не накапливает.
type DijkstraSnapshot struct {
	Directed      bool                 `json:"directed"`      // ориентированный ли граф
	Start         int                  `json:"start"`         // стартовая вершина
	Target        int                  `json:"target"`        // цель; -1 — не задана
	Vertices      []DijkstraVertexData `json:"vertices"`      // все вершины с раскладкой; не nil
	Edges         []DijkstraEdgeData   `json:"edges"`         // рёбра в направлении ввода; не nil
	AdjacencyList [][]DijkstraAdjEntry `json:"adjacencyList"` // взвешенный список смежности; не nil
	Dist          []int64              `json:"dist"`          // расстояния (-1 — не достигнута); не nil
	Prev          []int                `json:"prev"`          // предки (-1 — нет); не nil
	Processed     []int                `json:"processed"`     // порядок обработки вершин; не nil
	Active        int                  `json:"active"`        // активная вершина; -1 — нет
	EdgeCheck     *DijkstraEdgeCheck   `json:"edgeCheck"`     // активное ребро/релаксация; nil — шаг без ребра
	Entry         *DijkstraEntryData   `json:"entry"`         // запись кучи шага; nil — шаг без записи
	Heap          []DijkstraHeapEntry  `json:"heap"`          // очередь приоритетов как массив пар; не nil
	Path          []int                `json:"path"`          // путь до цели; пусто — пути нет/цели нет
	Operation     string               `json:"operation"`     // имя шага; пусто — исходный кадр
	Result        string               `json:"result"`        // итог Run; пусто — у шага нет итога
}

// DijkstraRun — Frame Renderer Дейкстры: строит взвешенный граф из входа и
// прогоняет алгоритм от старта в режиме наблюдения (ADR-0001). Исходный
// кадр показывает граф и начальные расстояния; далее по кадру на каждую
// вставку/извлечение записи и проверку ребра; финальный кадр восстанавливает
// путь (target >= 0) или подводит итог обхода. Цель не останавливает обход:
// обрабатывается вся достижимая компонента. Валидация входа и лимитов живёт
// в маршруте; ошибка здесь — защитный fallback (отклонение библиотеки).
func DijkstraRun(n int, edges []graphs.WeightedEdge, directed bool, start, target int, emit func(frame.Frame)) error {
	g, err := graphs.NewWeightedFromEdges(n, edges, directed)
	if err != nil {
		return fmt.Errorf("построение взвешенного графа: %w", err)
	}

	dist := make([]int64, n)
	prev := make([]int, n)
	for i := range dist {
		dist[i] = -1
		prev[i] = -1
	}
	dist[start] = 0

	r := &dijkstraFrames{
		directed:  directed,
		start:     start,
		target:    target,
		vertices:  dijkstraCircleLayout(n),
		edges:     dijkstraEdgeList(edges),
		adj:       dijkstraAdjacencyList(g),
		dist:      dist,
		prev:      prev,
		active:    -1,
		processed: []int{},
		heap:      []DijkstraHeapEntry{},
		path:      []int{},
		emit:      emit,
	}
	r.startFrame()
	res, err := g.Dijkstra(start, dijkstraEmitter{r})
	if err != nil {
		return fmt.Errorf("запуск Дейкстры: %w", err)
	}
	r.resultFrame(res)
	return nil
}

// DijkstraFrames — все кадры Дейкстры сразу (удобно для тестов).
func DijkstraFrames(n int, edges []graphs.WeightedEdge, directed bool, start, target int) ([]frame.Frame, error) {
	var frames []frame.Frame
	if err := DijkstraRun(n, edges, directed, start, target, func(f frame.Frame) { frames = append(frames, f) }); err != nil {
		return nil, err
	}
	return frames, nil
}

// dijkstraCircleLayout — детерминированная круговая раскладка: вершина 0
// наверху, остальные по часовой стрелке; координаты — единичная
// окружность, фронтенд масштабирует их в контейнер (как у kind="graph").
func dijkstraCircleLayout(n int) []DijkstraVertexData {
	vs := make([]DijkstraVertexData, n)
	for i := 0; i < n; i++ {
		angle := -math.Pi/2 + 2*math.Pi*float64(i)/float64(n)
		vs[i] = DijkstraVertexData{ID: i, X: math.Cos(angle), Y: math.Sin(angle)}
	}
	return vs
}

// dijkstraEdgeList — рёбра снимка в направлении ввода; не nil.
func dijkstraEdgeList(edges []graphs.WeightedEdge) []DijkstraEdgeData {
	out := make([]DijkstraEdgeData, 0, len(edges))
	for _, e := range edges {
		out = append(out, DijkstraEdgeData{From: e.U, To: e.V, Weight: e.Weight})
	}
	return out
}

// dijkstraAdjacencyList — взвешенный список смежности через публичный API
// WeightedGraph: соседи по возрастанию номеров вместе с весами. Не nil.
func dijkstraAdjacencyList(g *graphs.WeightedGraph) [][]DijkstraAdjEntry {
	list := make([][]DijkstraAdjEntry, g.N())
	for v := 0; v < g.N(); v++ {
		nbrs, weights, _ := g.Neighbors(v)
		entries := make([]DijkstraAdjEntry, len(nbrs))
		for i, u := range nbrs {
			entries[i] = DijkstraAdjEntry{Vertex: u, Weight: weights[i]}
		}
		list[v] = entries
	}
	return list
}

// dijkstraFrames — накапливает состояние между событиями и строит кадры.
type dijkstraFrames struct {
	directed          bool
	start             int
	target            int
	vertices          []DijkstraVertexData
	edges             []DijkstraEdgeData
	adj               [][]DijkstraAdjEntry
	dist              []int64
	prev              []int
	processed         []int
	active            int
	edgeCheck         *DijkstraEdgeCheck
	entry             *DijkstraEntryData
	heap              []DijkstraHeapEntry
	path              []int
	result            string
	operation         string
	initialPushFramed bool
	step              int
	emit              func(frame.Frame)
}

// dijkstraEmitter — адаптер algorithms.Emitter[graphs.DijkstraEvent] к
// сборщику кадров: одно событие → одно изменение состояния и один кадр.
type dijkstraEmitter struct{ r *dijkstraFrames }

func (e dijkstraEmitter) Emit(ev graphs.DijkstraEvent) {
	switch event := ev.(type) {
	case graphs.DijkstraInit:
		// Начальное состояние уже построено исходным кадром; копируем
		// массивы события, чтобы состояние рендерера не разошлось с
		// библиотекой, но отдельный кадр не создаём.
		copy(e.r.dist, event.Distance)
		copy(e.r.prev, event.Prev)
	case graphs.DijkstraPush:
		e.r.push(event)
	case graphs.DijkstraPop:
		e.r.pop(event)
	case graphs.DijkstraEdge:
		e.r.edge(event)
	}
}

// push — запись добавлена в кучу; очередь снимка берётся из события.
// Стартовая пара (0, start) — единственная вставка до проверки рёбер;
// initialPushFramed фиксирует, что она уже объяснена как инициализация.
// Специальное пояснение включается только при совпадении содержимого пары со
// стартом; вставка до неё объясняется нейтрально и не выдаёт себя за
// инициализацию или релаксацию. Эта ветка защитная: по текущему контракту
// Dijkstra стартовая пара всегда идёт первой, она оставлена на случай
// изменения порядка событий.
func (r *dijkstraFrames) push(ev graphs.DijkstraPush) {
	r.heap = dijkstraHeapEntries(ev.Queue)
	r.entry = &DijkstraEntryData{Distance: ev.Item.Priority, Vertex: ev.Item.Value, Stale: false}
	r.edgeCheck = nil
	r.operation = fmt.Sprintf("вставка (%d, %d)", ev.Item.Priority, ev.Item.Value)

	if !r.initialPushFramed {
		if ev.Item.Priority == 0 && ev.Item.Value == r.start {
			r.initialPushFramed = true
			r.frame(fmt.Sprintf(
				"Инициализация очереди: до проверки каких-либо рёбер кладём стартовую пару (%d, %d) — расстояние до стартовой вершины равно 0. Это исходная запись, а не улучшение расстояния релаксацией.",
				ev.Item.Priority, ev.Item.Value,
			))
			return
		}
		// Защитный путь для гипотетического события не в порядке контракта.
		r.frame(fmt.Sprintf(
			"Добавляем в кучу запись (%d, %d). Стартовая пара ещё не обработана, поэтому это обычная вставка — не инициализация и не улучшение расстояния.",
			ev.Item.Priority, ev.Item.Value,
		))
		return
	}

	r.frame(fmt.Sprintf(
		"Релаксация улучшила расстояние вершины %d: добавляем в кучу запись (%d, %d). Старую запись не удаляем — она будет пропущена при извлечении, если устареет.",
		ev.Item.Value, ev.Item.Priority, ev.Item.Value,
	))
}

// pop — запись извлечена из кучи: устаревшая пропускается, актуальная
// делает вершину обработанной. Очередь снимка — точный массив после Pop.
func (r *dijkstraFrames) pop(ev graphs.DijkstraPop) {
	r.heap = dijkstraHeapEntries(ev.Queue)
	r.entry = &DijkstraEntryData{Distance: ev.Item.Priority, Vertex: ev.Item.Value, Stale: ev.Stale}
	r.edgeCheck = nil
	r.active = ev.Item.Value

	if ev.Stale {
		r.operation = fmt.Sprintf("устаревшая запись (%d, %d)", ev.Item.Priority, ev.Item.Value)
		r.frame(fmt.Sprintf(
			"Извлекаем запись (%d, %d): она устарела — приоритет уже не равен текущему расстоянию вершины %d или вершина обработана раньше. Пропускаем запись и не сканируем её соседей.",
			ev.Item.Priority, ev.Item.Value, ev.Item.Value,
		))
		return
	}

	r.processed = append(r.processed, ev.Item.Value)
	r.operation = fmt.Sprintf("извлечение %d", ev.Item.Value)
	r.frame(fmt.Sprintf(
		"Извлекаем минимальную запись (%d, %d): вершина %d обработана (№%d). Сканируем её соседей по возрастанию номеров.",
		ev.Item.Priority, ev.Item.Value, ev.Item.Value, len(r.processed),
	))
}

// edge — проверка ребра U→V и исход релаксации; состояние расстояний и
// предков обновляется при строгом улучшении.
func (r *dijkstraFrames) edge(ev graphs.DijkstraEdge) {
	r.active = ev.U
	r.entry = nil
	r.edgeCheck = &DijkstraEdgeCheck{
		From:      ev.U,
		To:        ev.V,
		Weight:    ev.Weight,
		Candidate: ev.Cand,
		Relaxed:   ev.Relaxed,
	}
	r.operation = fmt.Sprintf("ребро %d→%d", ev.U, ev.V)

	if ev.Relaxed {
		r.dist[ev.V] = ev.Cand
		r.prev[ev.V] = ev.U
		r.frame(fmt.Sprintf(
			"Проверяем ребро %d→%d весом %d: кандидат dist[%d]+%d = %d меньше текущего расстояния вершины %d (%s) — улучшаем расстояние, ставим предком вершину %d и добавляем запись в кучу.",
			ev.U, ev.V, ev.Weight, ev.U, ev.Weight, ev.Cand, ev.V, dijkstraOldDistLabel(ev.DistV), ev.U,
		))
		return
	}

	r.frame(fmt.Sprintf(
		"Проверяем ребро %d→%d весом %d: кандидат dist[%d]+%d = %d не меньше текущего расстояния вершины %d (%s) — ничего не меняем; при равенстве предок сохраняется первым найденным.",
		ev.U, ev.V, ev.Weight, ev.U, ev.Weight, ev.Cand, ev.V, dijkstraOldDistLabel(ev.DistV),
	))
}

// dijkstraOldDistLabel — расстояние до релаксации для пояснений.
func dijkstraOldDistLabel(dist int64) string {
	if dist < 0 {
		return "не определено"
	}
	return fmt.Sprintf("%d", dist)
}

// dijkstraHeapEntries — очередь приоритетов события в проволочной форме
// снимка: массив пар (distance, vertex) в порядке кучи.
func dijkstraHeapEntries(items []structures.Item) []DijkstraHeapEntry {
	out := make([]DijkstraHeapEntry, len(items))
	for i, item := range items {
		out[i] = DijkstraHeapEntry{Distance: item.Priority, Vertex: item.Value}
	}
	return out
}

// startFrame — исходный кадр Run: полный снимок графа и начальных
// расстояний (старт 0, остальные -1) до первого события.
func (r *dijkstraFrames) startFrame() {
	r.active = -1
	targetNote := ""
	if r.target >= 0 {
		targetNote = fmt.Sprintf(" Цель — вершина %d (обход всё равно покрывает всю достижимую компоненту).", r.target)
	}
	r.frame(fmt.Sprintf(
		"Дейкстра на %s взвешенном графе: вершин %d, рёбер %d. Старт — вершина %d: её расстояние 0, у остальных -1 (не достигнуты). Соседи перебираются по возрастанию номеров.%s",
		dijkstraDirectedLabel(r.directed), len(r.vertices), len(r.edges), r.start, targetNote,
	))
}

// resultFrame — финальный кадр: обход завершён. С заданной целью
// восстанавливает кратчайший путь по предкам (недостижимая цель —
// нормальный итог «пути нет»); без цели подводит итог обхода.
func (r *dijkstraFrames) resultFrame(res *graphs.DijkstraResult) {
	r.active = -1
	r.entry = nil
	r.edgeCheck = nil
	r.operation = "итог"

	if r.target >= 0 {
		if path, ok := res.Path(r.start, r.target); ok {
			r.path = path
			r.result = fmt.Sprintf("кратчайший путь до %d: %s (стоимость %d)", r.target, dijkstraPathString(path), res.Dist[r.target])
			r.frame(fmt.Sprintf(
				"Обход завершён. Восстанавливаем кратчайший путь до вершины %d по предкам: %s. Стоимость пути %d равна итоговому расстоянию.",
				r.target, dijkstraPathString(path), res.Dist[r.target],
			))
			return
		}
		r.result = fmt.Sprintf("пути нет: вершина %d недостижима из %d", r.target, r.start)
		r.frame(fmt.Sprintf(
			"Обход завершён: вершина %d недостижима из старта %d (расстояние -1) — пути нет. Это нормальный результат, а не ошибка.",
			r.target, r.start,
		))
		return
	}

	r.result = fmt.Sprintf("обход завершён: обработано %d вершин", len(r.processed))
	r.frame(fmt.Sprintf(
		"Очередь опустела — обход завершён. Порядок обработки: %s. Расстояния от старта: %s.",
		dijkstraPathString(r.processed), dijkstraDistString(r.dist),
	))
}

// frame собирает самодостаточный кадр (ADR-0002): топология, взвешенный
// список смежности и всё состояние шага. Шаги нумеруются с 1: исходный
// кадр, затем по кадру на каждое событие и финальный кадр.
func (r *dijkstraFrames) frame(explanation string) {
	if r.emit == nil {
		return
	}
	r.step++
	r.emit(frame.Frame{
		Step:        r.step,
		Kind:        frame.KindDijkstra,
		Explanation: explanation,
		Data: DijkstraSnapshot{
			Directed:      r.directed,
			Start:         r.start,
			Target:        r.target,
			Vertices:      append([]DijkstraVertexData{}, r.vertices...),
			Edges:         append([]DijkstraEdgeData{}, r.edges...),
			AdjacencyList: dijkstraCopyAdjacency(r.adj),
			Dist:          append([]int64{}, r.dist...),
			Prev:          append([]int{}, r.prev...),
			Processed:     append([]int{}, r.processed...),
			Active:        r.active,
			EdgeCheck:     r.edgeCheck,
			Entry:         r.entry,
			Heap:          append([]DijkstraHeapEntry{}, r.heap...),
			Path:          append([]int{}, r.path...),
			Operation:     r.operation,
			Result:        r.result,
		},
	})
}

// dijkstraCopyAdjacency — глубокая копия взвешенного списка смежности; не nil.
func dijkstraCopyAdjacency(src [][]DijkstraAdjEntry) [][]DijkstraAdjEntry {
	out := make([][]DijkstraAdjEntry, len(src))
	for i, row := range src {
		out[i] = append([]DijkstraAdjEntry{}, row...)
	}
	return out
}

// dijkstraPathString — последовательность вершин в живой форме: «0 → 2 → 5».
func dijkstraPathString(vs []int) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = fmt.Sprintf("%d", v)
	}
	return strings.Join(parts, " → ")
}

// dijkstraDistString — расстояния по вершинам для пояснений: «0:0, 1:1, 2:-1».
func dijkstraDistString(dist []int64) string {
	parts := make([]string, len(dist))
	for v, d := range dist {
		parts[v] = fmt.Sprintf("%d:%d", v, d)
	}
	return strings.Join(parts, ", ")
}

// dijkstraDirectedLabel — режим графа для пояснений.
func dijkstraDirectedLabel(directed bool) string {
	if directed {
		return "ориентированном"
	}
	return "неориентированном"
}
