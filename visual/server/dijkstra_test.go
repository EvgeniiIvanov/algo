// Тесты шва 2 для маршрута /api/run/dijkstra (см. docs/SPEC.md): вход →
// SSE-поток → последовательность кадров kind="dijkstra". Покрываются
// известный граф с успешной и неуспешной релаксацией, устаревшая запись
// кучи, обработка всей достижимой компоненты при заданной цели, путь и
// «пути нет», верхняя граница потока 3A+4 и отклонение плохих параметров
// и лимитов до SSE.
package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/EvgeniiIvanov/algo/algorithms/graphs"
	"github.com/EvgeniiIvanov/algo/visual/frame"
	"github.com/EvgeniiIvanov/algo/visual/render"
)

// doRunDijkstra — запрос Run Дейкстры с готовыми query-параметрами.
func doRunDijkstra(t *testing.T, params url.Values) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/api/run/dijkstra?"+params.Encode(), nil)
	resp := httptest.NewRecorder()
	NewMux().ServeHTTP(resp, req)
	return resp
}

// dijkstraParams — параметры известного валидного запроса; переопределения
// через Set (пустая строка — настоящее пустое значение параметра).
func dijkstraParams(overrides map[string]string) url.Values {
	params := url.Values{
		"vertices": {"4"},
		"edges":    {"0 1 10\n0 2 1\n2 0 5\n2 1 1\n1 3 2\n2 3 4"},
		"directed": {"true"},
		"start":    {"0"},
		"target":   {"3"},
	}
	for k, v := range overrides {
		params.Set(k, v)
	}
	return params
}

// doRunDijkstraSSE — успешный Run: базовые проверки SSE-ответа + кадры.
func doRunDijkstraSSE(t *testing.T, params url.Values) []frame.Frame {
	t.Helper()

	resp := doRunDijkstra(t, params)
	assertSSE(t, resp)
	return readSSEFrames(t, resp)
}

// dijkstraData — снимок Дейкстры кадра после JSON-круговетки (map).
func dijkstraData(t *testing.T, f frame.Frame) map[string]any {
	t.Helper()

	data, ok := f.Data.(map[string]any)
	if !ok {
		t.Fatalf("кадр шага %d: data не является снимком: %#v", f.Step, f.Data)
	}
	return data
}

// dijkstraNum — целое число снимка (JSON-число приходит как float64).
func dijkstraNum(t *testing.T, f frame.Frame, value any, field string) int {
	t.Helper()

	n, ok := value.(float64)
	if !ok || n != float64(int(n)) {
		t.Fatalf("кадр шага %d: поле %s не целое число: %#v", f.Step, field, value)
	}
	return int(n)
}

// dijkstraInts — массив целых чисел снимка.
func dijkstraInts(t *testing.T, f frame.Frame, value any, field string) []int {
	t.Helper()

	raw, ok := value.([]any)
	if !ok {
		t.Fatalf("кадр шага %d: поле %s не массив: %#v", f.Step, field, value)
	}
	out := make([]int, len(raw))
	for i, item := range raw {
		out[i] = dijkstraNum(t, f, item, fmt.Sprintf("%s[%d]", field, i))
	}
	return out
}

// dijkstraHeapOf — очередь приоритетов кадра парами (distance, vertex).
func dijkstraHeapOf(t *testing.T, f frame.Frame) [][2]int {
	t.Helper()

	raw, ok := dijkstraData(t, f)["heap"].([]any)
	if !ok {
		t.Fatalf("кадр шага %d: heap не массив", f.Step)
	}
	out := make([][2]int, len(raw))
	for i, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: heap[%d] не объект: %#v", f.Step, i, item)
		}
		out[i] = [2]int{
			dijkstraNum(t, f, m["distance"], fmt.Sprintf("heap[%d].distance", i)),
			dijkstraNum(t, f, m["vertex"], fmt.Sprintf("heap[%d].vertex", i)),
		}
	}
	return out
}

// dijkstraEdgeCheckOf — проверяемое ребро шага и исход релаксации.
func dijkstraEdgeCheckOf(t *testing.T, f frame.Frame) (from, to int, relaxed bool, ok bool) {
	t.Helper()

	raw := dijkstraData(t, f)["edgeCheck"]
	if raw == nil {
		return 0, 0, false, false
	}
	m, ok := raw.(map[string]any)
	if !ok {
		t.Fatalf("кадр шага %d: edgeCheck не объект: %#v", f.Step, raw)
	}
	from = dijkstraNum(t, f, m["from"], "edgeCheck.from")
	to = dijkstraNum(t, f, m["to"], "edgeCheck.to")
	_ = dijkstraNum(t, f, m["weight"], "edgeCheck.weight")
	_ = dijkstraNum(t, f, m["candidate"], "edgeCheck.candidate")
	relaxed, ok = m["relaxed"].(bool)
	if !ok {
		t.Fatalf("кадр шага %d: edgeCheck.relaxed не булев", f.Step)
	}
	return from, to, relaxed, true
}

// dijkstraEntryOf — запись кучи шага: distance, vertex, stale, наличие.
func dijkstraEntryOf(t *testing.T, f frame.Frame) (distance, vertex int, stale bool, ok bool) {
	t.Helper()

	raw := dijkstraData(t, f)["entry"]
	if raw == nil {
		return 0, 0, false, false
	}
	m, ok := raw.(map[string]any)
	if !ok {
		t.Fatalf("кадр шага %d: entry не объект: %#v", f.Step, raw)
	}
	distance = dijkstraNum(t, f, m["distance"], "entry.distance")
	vertex = dijkstraNum(t, f, m["vertex"], "entry.vertex")
	stale, ok = m["stale"].(bool)
	if !ok {
		t.Fatalf("кадр шага %d: entry.stale не булев", f.Step)
	}
	return distance, vertex, stale, true
}

// assertDijkstraFrames — общий прогон последовательности кадров: шаги с 1
// по порядку и контрактные проверки каждого кадра.
func assertDijkstraFrames(t *testing.T, frames []frame.Frame, n int) {
	t.Helper()

	for i, f := range frames {
		if f.Step != i+1 {
			t.Fatalf("кадр %d: step = %d, ожидается %d", i, f.Step, i+1)
		}
		dijkstraData(t, f)
		if f.Kind != frame.KindDijkstra {
			t.Fatalf("кадр шага %d: kind = %q, ожидается %q", f.Step, f.Kind, frame.KindDijkstra)
		}
		if f.Explanation == "" {
			t.Fatalf("кадр шага %d: пустое пояснение", f.Step)
		}
		assertDijkstraFrame(t, f, n)
	}
}

// assertDijkstraFrame — контрактные проверки одного кадра kind="dijkstra":
// полный набор полей снимка, согласованность топологии и списка смежности,
// диапазоны расстояний/предков/обработанных вершин/активного ребра/записи
// кучи и пути.
func assertDijkstraFrame(t *testing.T, f frame.Frame, n int) {
	t.Helper()

	data := dijkstraData(t, f)
	for _, key := range []string{"directed", "start", "target", "vertices", "edges", "adjacencyList",
		"dist", "prev", "processed", "active", "edgeCheck", "entry", "heap", "path", "operation", "result"} {
		if _, has := data[key]; !has {
			t.Fatalf("кадр шага %d: в снимке нет поля %q", f.Step, key)
		}
	}
	if _, ok := data["directed"].(bool); !ok {
		t.Fatalf("кадр шага %d: directed не булев", f.Step)
	}

	rawVertices, ok := data["vertices"].([]any)
	if !ok || len(rawVertices) != n {
		t.Fatalf("кадр шага %d: vertices = %#v, ожидается %d вершин", f.Step, data["vertices"], n)
	}
	seen := map[int]bool{}
	for i, raw := range rawVertices {
		m, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: vertices[%d] не объект", f.Step, i)
		}
		id := dijkstraNum(t, f, m["id"], fmt.Sprintf("vertices[%d].id", i))
		if id != i || seen[id] {
			t.Fatalf("кадр шага %d: vertices[%d].id = %d, ожидается %d", f.Step, i, id, i)
		}
		seen[id] = true
		for _, field := range []string{"x", "y"} {
			if _, ok := m[field].(float64); !ok {
				t.Fatalf("кадр шага %d: vertices[%d].%s не число", f.Step, i, field)
			}
		}
	}

	rawEdges, ok := data["edges"].([]any)
	if !ok {
		t.Fatalf("кадр шага %d: edges не массив", f.Step)
	}
	for i, raw := range rawEdges {
		m, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: edges[%d] не объект", f.Step, i)
		}
		from := dijkstraNum(t, f, m["from"], fmt.Sprintf("edges[%d].from", i))
		to := dijkstraNum(t, f, m["to"], fmt.Sprintf("edges[%d].to", i))
		if !seen[from] || !seen[to] {
			t.Fatalf("кадр шага %d: edges[%d] ссылается на несуществующую вершину", f.Step, i)
		}
		if w := dijkstraNum(t, f, m["weight"], fmt.Sprintf("edges[%d].weight", i)); w < 0 {
			t.Fatalf("кадр шага %d: edges[%d].weight = %d, ожидается неотрицательный", f.Step, i, w)
		}
	}

	rawAdj, ok := data["adjacencyList"].([]any)
	if !ok || len(rawAdj) != n {
		t.Fatalf("кадр шага %d: adjacencyList = %#v, ожидается длина %d", f.Step, data["adjacencyList"], n)
	}
	for v, raw := range rawAdj {
		row, ok := raw.([]any)
		if !ok {
			t.Fatalf("кадр шага %d: adjacencyList[%d] не массив", f.Step, v)
		}
		prev := -1
		for i, entryRaw := range row {
			m, ok := entryRaw.(map[string]any)
			if !ok {
				t.Fatalf("кадр шага %d: adjacencyList[%d][%d] не объект", f.Step, v, i)
			}
			vertex := dijkstraNum(t, f, m["vertex"], fmt.Sprintf("adjacencyList[%d][%d].vertex", v, i))
			if vertex <= prev || vertex >= n {
				t.Fatalf("кадр шага %d: adjacencyList[%d][%d].vertex = %d вне порядка", f.Step, v, i, vertex)
			}
			prev = vertex
			if w := dijkstraNum(t, f, m["weight"], fmt.Sprintf("adjacencyList[%d][%d].weight", v, i)); w < 0 {
				t.Fatalf("кадр шага %d: вес в списке смежности отрицателен", f.Step)
			}
		}
	}

	dist := dijkstraInts(t, f, data["dist"], "dist")
	if len(dist) != n {
		t.Fatalf("кадр шага %d: dist длины %d, ожидается %d", f.Step, len(dist), n)
	}
	for v, d := range dist {
		if d < -1 {
			t.Fatalf("кадр шага %d: dist[%d] = %d меньше -1", f.Step, v, d)
		}
	}
	prev := dijkstraInts(t, f, data["prev"], "prev")
	if len(prev) != n {
		t.Fatalf("кадр шага %d: prev длины %d, ожидается %d", f.Step, len(prev), n)
	}
	for v, p := range prev {
		if p < -1 || p >= n {
			t.Fatalf("кадр шага %d: prev[%d] = %d вне диапазона", f.Step, v, p)
		}
	}
	processed := dijkstraInts(t, f, data["processed"], "processed")
	processedSeen := map[int]bool{}
	for _, v := range processed {
		if v < 0 || v >= n || processedSeen[v] {
			t.Fatalf("кадр шага %d: processed содержит недопустимую вершину %d", f.Step, v)
		}
		processedSeen[v] = true
	}
	active := dijkstraNum(t, f, data["active"], "active")
	if active < -1 || active >= n {
		t.Fatalf("кадр шага %d: active = %d вне диапазона", f.Step, active)
	}
	if _, _, _, ok := dijkstraEdgeCheckOf(t, f); !ok && data["edgeCheck"] != nil {
		t.Fatalf("кадр шага %d: edgeCheck не null и не объект", f.Step)
	}
	if _, _, _, ok := dijkstraEntryOf(t, f); !ok && data["entry"] != nil {
		t.Fatalf("кадр шага %d: entry не null и не объект", f.Step)
	}
	_ = dijkstraHeapOf(t, f)
	path := dijkstraInts(t, f, data["path"], "path")
	for _, v := range path {
		if v < 0 || v >= n {
			t.Fatalf("кадр шага %d: path содержит недопустимую вершину %d", f.Step, v)
		}
	}
	if _, ok := data["operation"].(string); !ok {
		t.Fatalf("кадр шага %d: operation не строка", f.Step)
	}
	if _, ok := data["result"].(string); !ok {
		t.Fatalf("кадр шага %d: result не строка", f.Step)
	}
}

// TestRunDijkstraSequence — известный граф: успешные релаксации, одна
// неуспешная (2→0), повторные вставки, устаревшие извлечения и финальный
// кратчайший путь 0 → 2 → 1 → 3 стоимостью 4.
func TestRunDijkstraSequence(t *testing.T) {
	frames := doRunDijkstraSSE(t, dijkstraParams(nil))
	assertDijkstraFrames(t, frames, 4)
	if len(frames) != 20 {
		t.Fatalf("кадров = %d, ожидается 20", len(frames))
	}

	// Исходный кадр: стартовое расстояние 0, остальные -1, куча пуста,
	// в ней ещё нет записи (DijkstraInit не создаёт отдельный кадр).
	start := frames[0]
	startData := dijkstraData(t, start)
	if got := dijkstraInts(t, start, startData["dist"], "dist"); !equalInts(got, []int{0, -1, -1, -1}) {
		t.Fatalf("исходный кадр: dist = %v, ожидается [0 -1 -1 -1]", got)
	}
	if got := dijkstraHeapOf(t, start); len(got) != 0 {
		t.Fatalf("исходный кадр: heap = %v, ожидается пустая", got)
	}
	if got := startData["active"].(float64); got != -1 {
		t.Fatalf("исходный кадр: active = %v, ожидается -1", got)
	}
	if !strings.Contains(start.Explanation, "Дейкстра") {
		t.Fatalf("исходный кадр: пояснение = %q", start.Explanation)
	}

	// Первая вставка — старт (0, 0) в пустую кучу: это инициализация до
	// проверки рёбер, а не улучшение расстояния релаксацией.
	if distance, vertex, stale, ok := dijkstraEntryOf(t, frames[1]); !ok || distance != 0 || vertex != 0 || stale {
		t.Fatalf("кадр шага 2: entry = (%d, %d, %v, %v), ожидается (0, 0, false, true)", distance, vertex, stale, ok)
	}
	if !strings.Contains(frames[1].Explanation, "Инициализация") || !strings.Contains(frames[1].Explanation, "стартовую пару (0, 0)") {
		t.Fatalf("кадр шага 2: пояснение = %q, ожидается объяснение инициализации стартовой пары", frames[1].Explanation)
	}
	if strings.Contains(frames[1].Explanation, "Релаксация") || strings.Contains(frames[1].Explanation, "устарел") {
		t.Fatalf("кадр шага 2: пояснение = %q, не должно говорить о релаксации или устаревшей записи", frames[1].Explanation)
	}
	// Последующие вставки по-прежнему объясняются улучшением релаксацией.
	laterPushes := 0
	for _, f := range frames[2:] {
		op, _ := dijkstraData(t, f)["operation"].(string)
		if !strings.HasPrefix(op, "вставка") {
			continue
		}
		laterPushes++
		if !strings.Contains(f.Explanation, "Релаксация улучшила") {
			t.Fatalf("кадр шага %d: пояснение вставки = %q, ожидается объяснение релаксации", f.Step, f.Explanation)
		}
	}
	if laterPushes == 0 {
		t.Fatalf("нет ни одной вставки после стартовой — сценарий не проверяет пояснение релаксации")
	}

	// Успешная и неуспешная релаксация различимы полем relaxed.
	var sawRelaxed, sawUnchanged bool
	var staleFrames []frame.Frame
	for _, f := range frames {
		from, to, relaxed, ok := dijkstraEdgeCheckOf(t, f)
		if ok {
			if relaxed {
				sawRelaxed = true
			} else {
				sawUnchanged = true
				if from != 2 || to != 0 {
					t.Fatalf("кадр шага %d: неожидаемая неуспешная релаксация %d→%d", f.Step, from, to)
				}
			}
		}
		if distance, vertex, stale, ok := dijkstraEntryOf(t, f); ok && stale {
			staleFrames = append(staleFrames, f)
			_ = distance
			_ = vertex
		}
	}
	if !sawRelaxed {
		t.Fatalf("нет кадра успешной релаксации")
	}
	if !sawUnchanged {
		t.Fatalf("нет кадра неуспешной релаксации (2→0)")
	}

	// Устаревшие записи: (5, 3) после улучшения dist[3] до 4 и (10, 1)
	// после обработки вершины 1.
	if len(staleFrames) != 2 {
		t.Fatalf("кадров с устаревшей записью = %d, ожидается 2", len(staleFrames))
	}
	wantStale := [][2]int{{5, 3}, {10, 1}}
	for i, f := range staleFrames {
		distance, vertex, stale, ok := dijkstraEntryOf(t, f)
		if !ok || !stale {
			t.Fatalf("кадр шага %d: ожидалась устаревшая запись", f.Step)
		}
		if distance != wantStale[i][0] || vertex != wantStale[i][1] {
			t.Fatalf("устаревшая запись %d = (%d, %d), ожидается %v", i, distance, vertex, wantStale[i])
		}
		if !strings.Contains(f.Explanation, "устарела") {
			t.Fatalf("кадр шага %d: пояснение = %q, ожидается упоминание устаревшей записи", f.Step, f.Explanation)
		}
	}

	// Финальный кадр: путь и стоимость, вся достижимая компонента обработана.
	last := frames[len(frames)-1]
	lastData := dijkstraData(t, last)
	if got := dijkstraInts(t, last, lastData["processed"], "processed"); !equalInts(got, []int{0, 2, 1, 3}) {
		t.Fatalf("финальный кадр: processed = %v, ожидается [0 2 1 3]", got)
	}
	if got := dijkstraInts(t, last, lastData["path"], "path"); !equalInts(got, []int{0, 2, 1, 3}) {
		t.Fatalf("финальный кадр: path = %v, ожидается [0 2 1 3]", got)
	}
	if result, _ := lastData["result"].(string); !strings.Contains(result, "0 → 2 → 1 → 3") || !strings.Contains(result, "стоимость 4") {
		t.Fatalf("финальный кадр: result = %q", result)
	}
	if !strings.Contains(last.Explanation, "кратчайший путь") {
		t.Fatalf("финальный кадр: пояснение = %q", last.Explanation)
	}
}

// TestRunDijkstraTargetDoesNotStopTraversal — заданная цель используется
// только для восстановления пути: обход обрабатывает всю достижимую
// компоненту.
func TestRunDijkstraTargetDoesNotStopTraversal(t *testing.T) {
	frames := doRunDijkstraSSE(t, dijkstraParams(map[string]string{"target": "1"}))
	assertDijkstraFrames(t, frames, 4)
	last := frames[len(frames)-1]
	lastData := dijkstraData(t, last)
	if got := dijkstraInts(t, last, lastData["processed"], "processed"); !equalInts(got, []int{0, 2, 1, 3}) {
		t.Fatalf("processed = %v, ожидается вся компонента [0 2 1 3]", got)
	}
	if got := dijkstraInts(t, last, lastData["path"], "path"); !equalInts(got, []int{0, 2, 1}) {
		t.Fatalf("path = %v, ожидается [0 2 1]", got)
	}
	if result, _ := lastData["result"].(string); !strings.Contains(result, "стоимость 2") {
		t.Fatalf("result = %q, ожидается стоимость пути 2", result)
	}
}

// TestRunDijkstraNoTarget — без цели финальный кадр подводит итог обхода,
// путь пуст.
func TestRunDijkstraNoTarget(t *testing.T) {
	frames := doRunDijkstraSSE(t, dijkstraParams(map[string]string{"target": ""}))
	assertDijkstraFrames(t, frames, 4)
	last := frames[len(frames)-1]
	lastData := dijkstraData(t, last)
	if got := dijkstraInts(t, last, lastData["path"], "path"); len(got) != 0 {
		t.Fatalf("path = %v, ожидается пустой", got)
	}
	if result, _ := lastData["result"].(string); !strings.Contains(result, "обход завершён") {
		t.Fatalf("result = %q, ожидается итог обхода", result)
	}
}

// TestRunDijkstraStartEqualsTarget — старт, равный цели, даёт путь из одной
// вершины стоимостью 0, а не «пути нет»; обход по-прежнему покрывает всю
// достижимую компоненту.
func TestRunDijkstraStartEqualsTarget(t *testing.T) {
	frames := doRunDijkstraSSE(t, dijkstraParams(map[string]string{"target": "0"}))
	assertDijkstraFrames(t, frames, 4)
	last := frames[len(frames)-1]
	lastData := dijkstraData(t, last)
	if got := dijkstraInts(t, last, lastData["path"], "path"); !equalInts(got, []int{0}) {
		t.Fatalf("path = %v, ожидается [0]", got)
	}
	if got := dijkstraInts(t, last, lastData["processed"], "processed"); !equalInts(got, []int{0, 2, 1, 3}) {
		t.Fatalf("processed = %v, ожидается [0 2 1 3]", got)
	}
	if result, _ := lastData["result"].(string); !strings.Contains(result, "кратчайший путь до 0: 0") || !strings.Contains(result, "стоимость 0") {
		t.Fatalf("result = %q, ожидается путь из одной вершины стоимостью 0", result)
	}
}

// TestRunDijkstraUnreachableTarget — недостижимая цель: «пути нет», а не
// ошибка; обработана вся достижимая компонента.
func TestRunDijkstraUnreachableTarget(t *testing.T) {
	frames := doRunDijkstraSSE(t, dijkstraParams(map[string]string{
		"vertices": "4",
		"edges":    "0 1 5",
		"start":    "0",
		"target":   "3",
	}))
	assertDijkstraFrames(t, frames, 4)
	last := frames[len(frames)-1]
	lastData := dijkstraData(t, last)
	if got := dijkstraInts(t, last, lastData["dist"], "dist"); !equalInts(got, []int{0, 5, -1, -1}) {
		t.Fatalf("dist = %v, ожидается [0 5 -1 -1]", got)
	}
	if got := dijkstraInts(t, last, lastData["processed"], "processed"); !equalInts(got, []int{0, 1}) {
		t.Fatalf("processed = %v, ожидается [0 1]", got)
	}
	if got := dijkstraInts(t, last, lastData["path"], "path"); len(got) != 0 {
		t.Fatalf("path = %v, ожидается пустой", got)
	}
	if result, _ := lastData["result"].(string); !strings.Contains(result, "пути нет") {
		t.Fatalf("result = %q, ожидается «пути нет»", result)
	}
}

// TestRunDijkstraZeroAndLoop — нулевые веса и петля допустимы и не ломают
// кадры.
func TestRunDijkstraZeroAndLoop(t *testing.T) {
	frames := doRunDijkstraSSE(t, dijkstraParams(map[string]string{
		"vertices": "3",
		"edges":    "0 1 0\n1 1 0\n1 2 0",
		"start":    "0",
		"target":   "2",
	}))
	assertDijkstraFrames(t, frames, 3)
	last := frames[len(frames)-1]
	lastData := dijkstraData(t, last)
	if got := dijkstraInts(t, last, lastData["dist"], "dist"); !equalInts(got, []int{0, 0, 0}) {
		t.Fatalf("dist = %v, ожидается [0 0 0]", got)
	}
	if got := dijkstraInts(t, last, lastData["path"], "path"); !equalInts(got, []int{0, 1, 2}) {
		t.Fatalf("path = %v, ожидается [0 1 2]", got)
	}
}

// TestRunDijkstraFrameCountBound — верхняя граница потока 3A+4, где A —
// суммарное число записей взвешенного списка смежности. На 100 directed
// рёбрах A = 100, граница — 304 кадра.
func TestRunDijkstraFrameCountBound(t *testing.T) {
	var b strings.Builder
	count := 0
	for u := 0; u < 20 && count < 100; u++ {
		for v := 0; v < 20 && count < 100; v++ {
			if u == v {
				continue
			}
			if count > 0 {
				b.WriteByte('\n')
			}
			fmt.Fprintf(&b, "%d %d %d", u, v, (u+v)%17)
			count++
		}
	}
	frames := doRunDijkstraSSE(t, dijkstraParams(map[string]string{
		"vertices": "20",
		"edges":    b.String(),
		"directed": "true",
		"start":    "0",
		"target":   "",
	}))
	assertDijkstraFrames(t, frames, 20)

	adj := dijkstraData(t, frames[0])["adjacencyList"].([]any)
	a := 0
	for _, row := range adj {
		a += len(row.([]any))
	}
	if a != 100 {
		t.Fatalf("A = %d, ожидается 100 (directed)", a)
	}
	if bound := 3*a + 4; len(frames) > bound {
		t.Fatalf("кадров %d выше верхней границы потока %d", len(frames), bound)
	}
}

// TestRunDijkstraFrameCountBoundUndirected — та же верхняя граница 3A+4 на
// undirected-графе: 100 рёбер без петель дают A = 200 (по записи на каждое
// направление), граница — 604 кадра. A считается по списку смежности
// первого кадра, а не по числу введённых рёбер.
func TestRunDijkstraFrameCountBoundUndirected(t *testing.T) {
	var b strings.Builder
	count := 0
	for u := 0; u < 20 && count < 100; u++ {
		for v := u + 1; v < 20 && count < 100; v++ {
			if count > 0 {
				b.WriteByte('\n')
			}
			fmt.Fprintf(&b, "%d %d %d", u, v, (u+v)%17)
			count++
		}
	}
	frames := doRunDijkstraSSE(t, dijkstraParams(map[string]string{
		"vertices": "20",
		"edges":    b.String(),
		"directed": "false",
		"start":    "0",
		"target":   "",
	}))
	assertDijkstraFrames(t, frames, 20)

	adj := dijkstraData(t, frames[0])["adjacencyList"].([]any)
	a := 0
	for _, row := range adj {
		a += len(row.([]any))
	}
	if a != 200 {
		t.Fatalf("A = %d, ожидается 200 (undirected)", a)
	}
	if bound := 3*a + 4; len(frames) > bound {
		t.Fatalf("кадров %d выше верхней границы потока %d", len(frames), bound)
	}
}

// TestRunDijkstraValidation — плохие, отсутствующие или вне-диапазона
// параметры, отрицательные веса, дубликаты и лимиты отвергаются до SSE
// (400 с JSON-ошибкой).
func TestRunDijkstraValidation(t *testing.T) {
	var many strings.Builder
	count := 0
	for u := 0; u < 20 && count < 101; u++ {
		for v := 0; v < 20 && count < 101; v++ {
			if u == v {
				continue
			}
			if count > 0 {
				many.WriteByte('\n')
			}
			fmt.Fprintf(&many, "%d %d 1", u, v)
			count++
		}
	}

	tests := []struct {
		name      string
		overrides map[string]string
		remove    []string
		want      string
	}{
		{"нет vertices", nil, []string{"vertices"}, "vertices обязателен"},
		{"vertices 0", map[string]string{"vertices": "0", "edges": ""}, nil, "от 1 до 20"},
		{"vertices 21", map[string]string{"vertices": "21"}, nil, "от 1 до 20"},
		{"vertices мусор", map[string]string{"vertices": "x"}, nil, "не удалось разобрать"},
		{"нет directed", nil, []string{"directed"}, "directed обязателен"},
		{"directed мусор", map[string]string{"directed": "yes"}, nil, "ровно true или false"},
		{"нет edges", nil, []string{"edges"}, "edges обязателен"},
		{"ребро из двух чисел", map[string]string{"edges": "0 1"}, nil, "ровно три числа"},
		{"ребро из четырёх чисел", map[string]string{"edges": "0 1 2 3"}, nil, "ровно три числа"},
		{"вершина ребра мусор", map[string]string{"edges": "x 1 2"}, nil, "не удалось разобрать"},
		{"вес мусор", map[string]string{"edges": "0 1 x"}, nil, "не удалось разобрать"},
		{"вершина вне диапазона", map[string]string{"edges": "0 4 1"}, nil, "вне диапазона вершин 0..3"},
		{"отрицательный вес", map[string]string{"edges": "0 1 -1"}, nil, "вес -1 вне диапазона"},
		{"вес выше 1000", map[string]string{"edges": "0 1 1001"}, nil, "вес 1001 вне диапазона"},
		{"дубликат directed", map[string]string{"edges": "0 1 5\n0 1 9"}, nil, "дубликат ребра"},
		{"нет start", nil, []string{"start"}, "start обязателен"},
		{"start вне диапазона", map[string]string{"start": "4"}, nil, "start 4 вне диапазона"},
		{"start мусор", map[string]string{"start": "x"}, nil, "не удалось разобрать"},
		{"target вне диапазона", map[string]string{"target": "4"}, nil, "target 4 вне диапазона"},
		{"target мусор", map[string]string{"target": "x"}, nil, "не удалось разобрать"},
		{"больше 100 рёбер", map[string]string{"vertices": "20", "edges": many.String()}, nil, "не более 100 рёбер"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := dijkstraParams(tt.overrides)
			for _, name := range tt.remove {
				params.Del(name)
			}
			assertRejectedBeforeSSE(t, doRunDijkstra(t, params), tt.want)
		})
	}

	t.Run("дубликат undirected в обратном порядке", func(t *testing.T) {
		params := dijkstraParams(map[string]string{
			"directed": "false",
			"edges":    "0 1 5\n1 0 7",
		})
		assertRejectedBeforeSSE(t, doRunDijkstra(t, params), "дубликат ребра")
	})

	t.Run("повторный параметр vertices", func(t *testing.T) {
		params := dijkstraParams(nil)
		params.Add("vertices", "5")
		assertRejectedBeforeSSE(t, doRunDijkstra(t, params), "задан 2 раз")
	})

	t.Run("повторный параметр edges", func(t *testing.T) {
		params := dijkstraParams(nil)
		params.Add("edges", "0 1 1")
		assertRejectedBeforeSSE(t, doRunDijkstra(t, params), "задан 2 раз")
	})
}

// TestRunDijkstraEmptyEdges — пустое значение edges — валидный граф без
// рёбер: достижим только старт, остальные расстояния -1.
func TestRunDijkstraEmptyEdges(t *testing.T) {
	frames := doRunDijkstraSSE(t, dijkstraParams(map[string]string{
		"edges":  "",
		"start":  "2",
		"target": "",
	}))
	assertDijkstraFrames(t, frames, 4)
	last := frames[len(frames)-1]
	lastData := dijkstraData(t, last)
	if got := dijkstraInts(t, last, lastData["dist"], "dist"); !equalInts(got, []int{-1, -1, 0, -1}) {
		t.Fatalf("dist = %v, ожидается [-1 -1 0 -1]", got)
	}
	if got := dijkstraInts(t, last, lastData["processed"], "processed"); !equalInts(got, []int{2}) {
		t.Fatalf("processed = %v, ожидается [2]", got)
	}
}

// TestRunDijkstraMatchesDirectRenderer — кадры эндпоинта совпадают с кадрами,
// собранными напрямую у рендерера.
func TestRunDijkstraMatchesDirectRenderer(t *testing.T) {
	edges := []graphs.WeightedEdge{
		{U: 0, V: 1, Weight: 10},
		{U: 0, V: 2, Weight: 1},
		{U: 2, V: 0, Weight: 5},
		{U: 2, V: 1, Weight: 1},
		{U: 1, V: 3, Weight: 2},
		{U: 2, V: 3, Weight: 4},
	}

	frames := doRunDijkstraSSE(t, dijkstraParams(nil))
	want, err := render.DijkstraFrames(4, edges, true, 0, 3)
	if err != nil {
		t.Fatalf("рендерер вернул ошибку: %v", err)
	}
	if len(frames) != len(want) {
		t.Fatalf("кадров = %d, рендерер даёт %d", len(frames), len(want))
	}
	for i := range want {
		aw, _ := json.Marshal(toWire(t, frames[i]))
		bw, _ := json.Marshal(toWire(t, want[i]))
		if !bytes.Equal(aw, bw) {
			t.Errorf("кадр %d отличается: эндпоинт %s, рендерер %s", i, aw, bw)
		}
	}
}

// equalInts — равенство двух целочисленных последовательностей.
func equalInts(got, want []int) bool {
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
