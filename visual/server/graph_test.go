// Тесты шва 2 для маршрута /api/run/graph (см. docs/SPEC.md): вход →
// SSE-поток → последовательность кадров kind="graph". Покрываются известный
// граф с полной последовательностью кадров (вход, ребро, выход, путь
// рекурсии, visited), граф без рёбер, изолированные вершины, петля,
// directed-режим, верхняя граница потока и отклонение плохих параметров
// и лимитов до SSE.
package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/EvgeniiIvanov/algo/algorithms/graphs"
	"github.com/EvgeniiIvanov/algo/visual/frame"
	"github.com/EvgeniiIvanov/algo/visual/render"
)

// graphEdgeStates — закрытое множество состояний ребра в edgeCheck.
var graphEdgeStates = map[string]bool{
	render.GraphEdgeDiscover: true,
	render.GraphEdgeSkip:     true,
}

// doRunGraph — запрос Run графа с готовыми query-параметрами.
func doRunGraph(t *testing.T, params url.Values) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/api/run/graph?"+params.Encode(), nil)
	resp := httptest.NewRecorder()
	NewMux().ServeHTTP(resp, req)

	return resp
}

// graphParams — параметры известного валидного запроса; переопределения
// через Set (пустая строка — настоящее пустое значение параметра).
func graphParams(overrides map[string]string) url.Values {
	params := url.Values{
		"vertices": {"4"},
		"edges":    {"0 1\n0 2\n1 3\n2 3"},
		"directed": {"false"},
		"mode":     {"dfs"},
		"start":    {"0"},
	}
	for k, v := range overrides {
		params.Set(k, v)
	}
	return params
}

// doRunGraphSSE — успешный Run: базовые проверки SSE-ответа + кадры.
func doRunGraphSSE(t *testing.T, params url.Values) []frame.Frame {
	t.Helper()

	resp := doRunGraph(t, params)
	assertSSE(t, resp)
	return readSSEFrames(t, resp)
}

// graphData — снимок графа кадра после JSON-кругосветки (map).
func graphData(t *testing.T, f frame.Frame) map[string]any {
	t.Helper()

	data, ok := f.Data.(map[string]any)
	if !ok {
		t.Fatalf("кадр шага %d: data не является снимком: %#v", f.Step, f.Data)
	}
	return data
}

// assertGraphFrames — общий прогон последовательности кадров: шаги с 1
// по порядку и контрактные проверки каждого кадра.
func assertGraphFrames(t *testing.T, frames []frame.Frame, n int) {
	t.Helper()

	for i, f := range frames {
		if f.Step != i+1 {
			t.Fatalf("кадр %d: step = %d, ожидается %d", i, f.Step, i+1)
		}
		assertGraphFrame(t, f, n)
	}
}

// assertGraphFrame — контрактные проверки одного кадра kind="graph":
// kind, непустое пояснение, форма снимка (полный набор полей), топология
// n вершин с уникальными ID и координатами на единичной окружности,
// согласованность списка смежности и матрицы с рёбрами, диапазоны
// active/path/visited и edgeCheck.
func assertGraphFrame(t *testing.T, f frame.Frame, n int) {
	t.Helper()

	if f.Kind != frame.KindGraph {
		t.Fatalf("кадр шага %d: kind = %q, ожидается %q", f.Step, f.Kind, frame.KindGraph)
	}
	if f.Explanation == "" {
		t.Fatalf("кадр шага %d: пустое пояснение", f.Step)
	}
	data := graphData(t, f)

	// Все поля снимка присутствуют в проволочной форме: null тоже контракт.
	for _, key := range []string{"mode", "directed", "start", "vertices", "edges",
		"adjacencyList", "matrix", "active", "path", "visited", "edgeCheck", "operation", "result"} {
		if _, has := data[key]; !has {
			t.Fatalf("кадр шага %d: в снимке нет поля %q", f.Step, key)
		}
	}
	if mode, _ := data["mode"].(string); mode != render.GraphModeDFS {
		t.Fatalf("кадр шага %d: mode = %q, ожидается %q", f.Step, mode, render.GraphModeDFS)
	}

	rawVertices, ok := data["vertices"].([]any)
	if !ok {
		t.Fatalf("кадр шага %d: vertices не массив: %#v", f.Step, data["vertices"])
	}
	if len(rawVertices) != n {
		t.Fatalf("кадр шага %d: вершин в снимке %d, ожидается %d", f.Step, len(rawVertices), n)
	}
	seen := map[int]bool{}
	for _, e := range rawVertices {
		v, ok := e.(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: вершина снимка не объект: %#v", f.Step, e)
		}
		id := int(v["id"].(float64))
		if id < 0 || id >= n || seen[id] {
			t.Fatalf("кадр шага %d: id вершины %d вне диапазона 0..%d или не уникален", f.Step, id, n-1)
		}
		seen[id] = true
		x, y := v["x"].(float64), v["y"].(float64)
		// Круговая раскладка: координаты на единичной окружности (с погрешностью).
		if r := x*x + y*y; r < 0.99 || r > 1.01 {
			t.Fatalf("кадр шага %d: вершина %d вне единичной окружности: (%f, %f)", f.Step, id, x, y)
		}
	}

	// Рёбра в направлении ввода: вершины существуют.
	rawEdges, ok := data["edges"].([]any)
	if !ok {
		t.Fatalf("кадр шага %d: edges не массив: %#v", f.Step, data["edges"])
	}
	for _, e := range rawEdges {
		edge, ok := e.(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: ребро снимка не объект: %#v", f.Step, e)
		}
		for _, field := range []string{"from", "to"} {
			id := int(edge[field].(float64))
			if id < 0 || id >= n {
				t.Fatalf("кадр шага %d: ребро ссылается на вершину %d вне диапазона 0..%d", f.Step, id, n-1)
			}
		}
	}

	// Оба представления в кадре: список смежности из n списков, ссылки на
	// существующие вершины по возрастанию; матрица n×n из нулей и единиц.
	rawList, ok := data["adjacencyList"].([]any)
	if !ok || len(rawList) != n {
		t.Fatalf("кадр шага %d: adjacencyList не массив из %d списков: %#v", f.Step, n, data["adjacencyList"])
	}
	for u, row := range rawList {
		nbrs, ok := row.([]any)
		if !ok {
			t.Fatalf("кадр шага %d: adjacencyList[%d] не массив: %#v", f.Step, u, row)
		}
		prev := -1
		for _, nb := range nbrs {
			v := int(nb.(float64))
			if v <= prev || v >= n {
				t.Fatalf("кадр шага %d: adjacencyList[%d] = %v — соседи не по возрастанию или вне диапазона", f.Step, u, nbrs)
			}
			prev = v
		}
	}
	rawMatrix, ok := data["matrix"].([]any)
	if !ok || len(rawMatrix) != n {
		t.Fatalf("кадр шага %d: matrix не массив из %d строк: %#v", f.Step, n, data["matrix"])
	}
	for _, row := range rawMatrix {
		cells, ok := row.([]any)
		if !ok || len(cells) != n {
			t.Fatalf("кадр шага %d: строка матрицы не массив из %d ячеек: %#v", f.Step, n, row)
		}
		for _, c := range cells {
			if v := c.(float64); v != 0 && v != 1 {
				t.Fatalf("кадр шага %d: ячейка матрицы = %v, ожидается 0 или 1", f.Step, v)
			}
		}
	}

	// Состояние хода: active -1 или существующая вершина; path и visited —
	// существующие вершины, позиции с 1.
	active := int(data["active"].(float64))
	if active != -1 && (active < 0 || active >= n) {
		t.Fatalf("кадр шага %d: active = %d вне диапазона (-1 или 0..%d)", f.Step, active, n-1)
	}
	rawPath, ok := data["path"].([]any)
	if !ok {
		t.Fatalf("кадр шага %d: path не массив: %#v", f.Step, data["path"])
	}
	for _, p := range rawPath {
		v := int(p.(float64))
		if v < 0 || v >= n || !seen[v] {
			t.Fatalf("кадр шага %d: путь рекурсии содержит %d — не вершину снимка", f.Step, v)
		}
	}
	rawVisited, ok := data["visited"].([]any)
	if !ok {
		t.Fatalf("кадр шага %d: visited не массив: %#v", f.Step, data["visited"])
	}
	for i, v := range rawVisited {
		visit, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: посещение не объект {vertex, position}: %#v", f.Step, v)
		}
		if vertex := int(visit["vertex"].(float64)); vertex < 0 || vertex >= n {
			t.Fatalf("кадр шага %d: посещение вершины %d вне диапазона 0..%d", f.Step, vertex, n-1)
		}
		if pos := int(visit["position"].(float64)); pos != i+1 {
			t.Fatalf("кадр шага %d: позиция посещения %d = %d, ожидается сквозная нумерация %d", f.Step, i, pos, i+1)
		}
	}

	// edgeCheck: null или объект {from, to, state} из закрытого множества.
	check := data["edgeCheck"]
	if check != nil {
		m, ok := check.(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: edgeCheck не объект: %#v", f.Step, check)
		}
		if len(m) != 3 {
			t.Fatalf("кадр шага %d: edgeCheck = %#v, ожидается ровно {from, to, state}", f.Step, m)
		}
		state, _ := m["state"].(string)
		if !graphEdgeStates[state] {
			t.Fatalf("кадр шага %d: edgeCheck.state = %q вне закрытого множества", f.Step, state)
		}
	}
}

// graphEdgeCheckOf — edgeCheck кадра или nil.
func graphEdgeCheckOf(t *testing.T, f frame.Frame) (from, to int, state string, isNull bool) {
	t.Helper()

	raw := graphData(t, f)["edgeCheck"]
	if raw == nil {
		return 0, 0, "", true
	}
	m := raw.(map[string]any)
	return int(m["from"].(float64)), int(m["to"].(float64)), m["state"].(string), false
}

// assertEdgeCheck — в кадре объект {from, to, state} с ожидаемыми значениями.
func assertGraphEdgeCheck(t *testing.T, f frame.Frame, from, to int, state string) {
	t.Helper()

	gotFrom, gotTo, gotState, isNull := graphEdgeCheckOf(t, f)
	if isNull {
		t.Fatalf("кадр шага %d: edgeCheck = null, ожидается {%d, %d, %s}", f.Step, from, to, state)
	}
	if gotFrom != from || gotTo != to || gotState != state {
		t.Fatalf("кадр шага %d: edgeCheck = {%d, %d, %s}, ожидается {%d, %d, %s}",
			f.Step, gotFrom, gotTo, gotState, from, to, state)
	}
}

// graphIntsOf — слайс целых из JSON-массива снимка.
func graphIntsOf(t *testing.T, f frame.Frame, field string) []int {
	t.Helper()

	raw, ok := graphData(t, f)[field].([]any)
	if !ok {
		t.Fatalf("кадр шага %d: поле %s не массив: %#v", f.Step, field, graphData(t, f)[field])
	}
	out := make([]int, len(raw))
	for i, v := range raw {
		out[i] = int(v.(float64))
	}
	return out
}

// assertGraphInts — сверка слайса целых в снимке кадра.
func assertGraphInts(t *testing.T, f frame.Frame, field string, want ...int) {
	t.Helper()

	got := graphIntsOf(t, f, field)
	if len(got) != len(want) {
		t.Fatalf("кадр шага %d: %s = %v, ожидается %v", f.Step, field, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("кадр шага %d: %s = %v, ожидается %v", f.Step, field, got, want)
		}
	}
}

// graphIntMatrix — матрица целых из JSON-массива массивов снимка
// (adjacencyList или matrix): содержимое, привязанное к известным рёбрам
// ввода, а не только форма.
func graphIntMatrix(t *testing.T, f frame.Frame, field string) [][]int {
	t.Helper()

	raw, ok := graphData(t, f)[field].([]any)
	if !ok {
		t.Fatalf("кадр шага %d: поле %s не массив: %#v", f.Step, field, graphData(t, f)[field])
	}
	out := make([][]int, len(raw))
	for i, row := range raw {
		cells, ok := row.([]any)
		if !ok {
			t.Fatalf("кадр шага %d: %s[%d] не массив: %#v", f.Step, field, i, row)
		}
		out[i] = make([]int, len(cells))
		for j, c := range cells {
			out[i][j] = int(c.(float64))
		}
	}
	return out
}

// graphVisitedOf — посещённые вершины кадра в порядке обхода.
func graphVisitedOf(t *testing.T, f frame.Frame) []int {
	t.Helper()

	raw, ok := graphData(t, f)["visited"].([]any)
	if !ok {
		t.Fatalf("кадр шага %d: visited не массив: %#v", f.Step, graphData(t, f)["visited"])
	}
	out := make([]int, len(raw))
	for i, v := range raw {
		out[i] = int(v.(map[string]any)["vertex"].(float64))
	}
	return out
}

// graphExplanationHas — у кадра проверяется содержимое пояснения.
func graphExplanationHas(t *testing.T, f frame.Frame, substrings ...string) {
	t.Helper()

	for _, s := range substrings {
		if !strings.Contains(f.Explanation, s) {
			t.Fatalf("пояснение кадра шага %d = %q, ожидается упоминание %q", f.Step, f.Explanation, s)
		}
	}
}

// TestRunGraphDFSSequence — известный связный граф: исходный кадр, далее
// кадр на каждое событие DFS; путь рекурсии растёт при спуске, активная
// вершина возвращается при выходе, visited с порядком посещения.
func TestRunGraphDFSSequence(t *testing.T) {
	// adj: 0:[1,2], 1:[0,3], 2:[0,3], 3:[1,2]; DFS(0): 0 → 1 → 3 → 2.
	frames := doRunGraphSSE(t, graphParams(nil))
	assertGraphFrames(t, frames, 4)
	if len(frames) != 17 { // 1 старт + 4 входа + 4 выхода + 8 рёбер
		t.Fatalf("кадров = %d, ожидается 17", len(frames))
	}

	// Стартовый кадр: полный снимок без хода.
	start := frames[0]
	if got := graphData(t, start)["active"].(float64); got != -1 {
		t.Fatalf("стартовый кадр: active = %v, ожидается -1", got)
	}
	assertGraphInts(t, start, "path")
	if visited := graphVisitedOf(t, start); len(visited) != 0 {
		t.Fatalf("стартовый кадр: visited = %v, ожидается пустой", visited)
	}
	if _, _, _, isNull := graphEdgeCheckOf(t, start); !isNull {
		t.Fatalf("стартовый кадр: edgeCheck не null")
	}
	if op, _ := graphData(t, start)["operation"].(string); op != "" {
		t.Fatalf("стартовый кадр: operation = %q, ожидается пустая строка", op)
	}
	if startVal, _ := graphData(t, start)["start"].(float64); startVal != 0 {
		t.Fatalf("стартовый кадр: start = %v, ожидается 0", startVal)
	}
	graphExplanationHas(t, start, "Рекурсивный DFS", "неориентированном графе", "вершина 0")

	// Содержимое представлений привязано к известным рёбрам ввода, а не
	// только к форме: список и матрица строятся из тех же четырёх пар.
	wantList := [][]int{{1, 2}, {0, 3}, {0, 3}, {1, 2}}
	if got := graphIntMatrix(t, start, "adjacencyList"); !reflect.DeepEqual(got, wantList) {
		t.Fatalf("стартовый кадр: adjacencyList = %v, ожидается %v (по рёбрам ввода)", got, wantList)
	}
	wantMatrix := [][]int{
		{0, 1, 1, 0},
		{1, 0, 0, 1},
		{1, 0, 0, 1},
		{0, 1, 1, 0},
	}
	if got := graphIntMatrix(t, start, "matrix"); !reflect.DeepEqual(got, wantMatrix) {
		t.Fatalf("стартовый кадр: matrix = %v, ожидается %v (по рёбрам ввода)", got, wantMatrix)
	}

	// Вход в вершину 0: путь из одной вершины, первое посещение.
	assertGraphInts(t, frames[1], "path", 0)
	if got := graphVisitedOf(t, frames[1]); len(got) != 1 || got[0] != 0 {
		t.Fatalf("кадр шага 2: visited = %v, ожидается [0]", got)
	}
	graphExplanationHas(t, frames[1], "Входим в вершину 0", "Путь рекурсии: 0")

	// Первое ребро 0→1 — discover: спуск в непосещённого соседа.
	assertGraphEdgeCheck(t, frames[2], 0, 1, render.GraphEdgeDiscover)
	graphExplanationHas(t, frames[2], "ещё не посещена")

	// Вход в вершину 3 в конце пути рекурсии 0→1→3.
	assertGraphInts(t, frames[6], "path", 0, 1, 3)
	graphExplanationHas(t, frames[6], "Путь рекурсии: 0 → 1 → 3")

	// Ребро к родителю 1 — skip: вершина уже посещена.
	assertGraphEdgeCheck(t, frames[7], 3, 1, render.GraphEdgeSkip)

	// Кадр максимальной глубины: путь 0→1→3→2, четыре посещения.
	assertGraphInts(t, frames[9], "path", 0, 1, 3, 2)
	if got, want := graphVisitedOf(t, frames[9]), []int{0, 1, 3, 2}; !equalGraphInts(got, want) {
		t.Fatalf("кадр шага 10: visited = %v, ожидается %v (фактический порядок обхода)", got, want)
	}

	// Ребро 2→0 — skip: обратное ребро к корню.
	assertGraphEdgeCheck(t, frames[10], 2, 0, render.GraphEdgeSkip)
	// Ребро 0→2 после возвратов — skip: вершина 2 посещена в глубине.
	assertGraphEdgeCheck(t, frames[15], 0, 2, render.GraphEdgeSkip)
	graphExplanationHas(t, frames[15], "уже посещена")

	// Выход из вершины 2: активной становится вершина возврата 3.
	if got := graphData(t, frames[12])["active"].(float64); got != 3 {
		t.Fatalf("кадр шага 13: active = %v, ожидается 3 (возврат)", got)
	}
	graphExplanationHas(t, frames[12], "Выходим из вершины 2", "возврат в вершину 3")

	// Финальный кадр: путь пуст, активной вершины нет, порядок полный.
	last := frames[16]
	assertGraphInts(t, last, "path")
	if got := graphData(t, last)["active"].(float64); got != -1 {
		t.Fatalf("финальный кадр: active = %v, ожидается -1", got)
	}
	if got, want := graphVisitedOf(t, last), []int{0, 1, 3, 2}; !equalGraphInts(got, want) {
		t.Fatalf("финальный кадр: visited = %v, ожидается %v", got, want)
	}
	graphExplanationHas(t, last, "Выходим из вершины 0", "путь рекурсии пуст")
}

func equalGraphInts(got, want []int) bool {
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

// TestRunGraphNoEdgesSSE — граф без рёбер: параметр edges — пустая строка,
// изолированная стартовая вершина; три кадра (старт, вход, выход).
func TestRunGraphNoEdgesSSE(t *testing.T) {
	frames := doRunGraphSSE(t, graphParams(map[string]string{
		"vertices": "3",
		"edges":    "",
		"start":    "1",
	}))
	assertGraphFrames(t, frames, 3)
	if len(frames) != 3 { // 1 старт + вход + выход
		t.Fatalf("кадров = %d, ожидается 3", len(frames))
	}
	if got, _ := graphData(t, frames[0])["edges"].([]any); len(got) != 0 {
		t.Fatalf("стартовый кадр: edges = %v, ожидается пустой", got)
	}
	assertGraphInts(t, frames[1], "path", 1)
	assertGraphInts(t, frames[2], "path")
	// Оба представления отражают граф без рёбер.
	list, _ := graphData(t, frames[0])["adjacencyList"].([]any)
	if len(list) != 3 {
		t.Fatalf("стартовый кадр: adjacencyList = %v, ожидается 3 пустых списка", list)
	}
	graphExplanationHas(t, frames[0], "рёбер 0")
}

// TestRunGraphDirectedLoopSSE — directed-граф с петлёй: петля даёт одно
// событие ребра к себе (skip), повторного входа нет; вершина 1 недостижима
// из вершины 0 по входящему ребру 0→1... обход заканчивается на 0.
func TestRunGraphDirectedLoopSSE(t *testing.T) {
	frames := doRunGraphSSE(t, graphParams(map[string]string{
		"vertices": "2",
		"edges":    "0 0\n0 1",
		"directed": "true",
	}))
	assertGraphFrames(t, frames, 2)
	if len(frames) != 7 { // 1 старт + вход 0 + ребро 0→0 + ребро 0→1 + вход 1 + выход 1 + выход 0
		t.Fatalf("кадров = %d, ожидается 7", len(frames))
	}
	assertGraphEdgeCheck(t, frames[2], 0, 0, render.GraphEdgeSkip)
	assertGraphEdgeCheck(t, frames[3], 0, 1, render.GraphEdgeDiscover)
	// Петля в матрице — единица на диагонали.
	matrix, _ := graphData(t, frames[0])["matrix"].([]any)
	if got := matrix[0].([]any)[0].(float64); got != 1 {
		t.Fatalf("матрица directed-петли: m[0][0] = %v, ожидается 1", got)
	}
	if got, _ := graphData(t, frames[0])["directed"].(bool); !got {
		t.Fatalf("стартовый кадр: directed = false, ожидается true")
	}
	// Финал: посещена только 0 — вершина 1 недостижима из 0 (ребро 0→1 есть,
	// но directed-обход идёт по стрелкам: 0→1 достижима; проверяем фактический порядок).
	last := frames[len(frames)-1]
	if got, want := graphVisitedOf(t, last), []int{0, 1}; !equalGraphInts(got, want) {
		t.Fatalf("финальный кадр: visited = %v, ожидается %v", got, want)
	}
}

// TestRunGraphDirectedOppositeEdgesSSE — в directed противоположные
// направления — разные рёбра: оба принимаются и оба проверяются.
func TestRunGraphDirectedOppositeEdgesSSE(t *testing.T) {
	frames := doRunGraphSSE(t, graphParams(map[string]string{
		"vertices": "2",
		"edges":    "0 1\n1 0",
		"directed": "true",
	}))
	assertGraphFrames(t, frames, 2)
	if len(frames) != 7 { // 1 старт + вход/ребро/вход/ребро/выход/выход
		t.Fatalf("кадров = %d, ожидается 7", len(frames))
	}
	assertGraphEdgeCheck(t, frames[2], 0, 1, render.GraphEdgeDiscover)
	assertGraphEdgeCheck(t, frames[4], 1, 0, render.GraphEdgeSkip)
}

// TestRunGraphDisconnectedReachableOnlySSE — несвязный граф: visited
// содержит только вершины, достижимые из старта (компонента {0,1,2} при
// старте 1); вершины второй компоненты {3,4} не посещаются ни на одном
// кадре, но полная топология и оба представления видны в каждом кадре.
// Проверки содержимого кадров — без сверки с рендерером (он и так автор
// кадров): порядок обхода и недостижимость читаются из потока напрямую.
func TestRunGraphDisconnectedReachableOnlySSE(t *testing.T) {
	frames := doRunGraphSSE(t, graphParams(map[string]string{
		"vertices": "5",
		"edges":    "0 1\n1 2\n3 4",
		"start":    "1",
	}))
	assertGraphFrames(t, frames, 5)
	// 1 старт + 3 входа + 3 выхода + 4 проверки рёбер (по списку смежности
	// компоненты старта: 0:[1], 1:[0,2], 2:[1]).
	if len(frames) != 11 {
		t.Fatalf("кадров = %d, ожидается 11", len(frames))
	}

	// Финальный порядок посещения — фактический обход компоненты старта:
	// DFS(1) идёт 1 → 0 → 2, вершины 3 и 4 недостижимы из старта.
	last := frames[len(frames)-1]
	if got, want := graphVisitedOf(t, last), []int{1, 0, 2}; !equalGraphInts(got, want) {
		t.Fatalf("финальный кадр: visited = %v, ожидается %v — только достижимые из старта", got, want)
	}
	// Ни один кадр не отмечает вершину другой компоненты посещённой.
	for _, f := range frames {
		for _, v := range graphVisitedOf(t, f) {
			if v == 3 || v == 4 {
				t.Fatalf("кадр шага %d: visited содержит %d из недостижимой компоненты {3, 4}", f.Step, v)
			}
		}
	}

	// Полная топология на стартовом кадре: обе компоненты в представлениях.
	start := frames[0]
	wantList := [][]int{{1}, {0, 2}, {1}, {4}, {3}}
	if got := graphIntMatrix(t, start, "adjacencyList"); !reflect.DeepEqual(got, wantList) {
		t.Fatalf("стартовый кадр: adjacencyList = %v, ожидается %v (включая компоненту {3, 4})", got, wantList)
	}
	wantMatrix := [][]int{
		{0, 1, 0, 0, 0},
		{1, 0, 1, 0, 0},
		{0, 1, 0, 0, 0},
		{0, 0, 0, 0, 1},
		{0, 0, 0, 1, 0},
	}
	if got := graphIntMatrix(t, start, "matrix"); !reflect.DeepEqual(got, wantMatrix) {
		t.Fatalf("стартовый кадр: matrix = %v, ожидается %v (включая компоненту {3, 4})", got, wantMatrix)
	}
}

// TestRunGraphCyclesEmptyGraphSSE — cycles на пустом графе (0 вершин) —
// валидный Run (AC тикета): единственный кадр kind="graph" с итогом
// «циклов нет», а не отклонение входа. Непустой поиск циклов — тикет 48.
func TestRunGraphCyclesEmptyGraphSSE(t *testing.T) {
	params := url.Values{
		"vertices": {"0"},
		"edges":    {""},
		"directed": {"true"},
		"mode":     {"cycles"},
	}
	frames := doRunGraphSSE(t, params)
	if len(frames) != 1 {
		t.Fatalf("кадров = %d, ожидается 1 (кадр с итогом)", len(frames))
	}
	f := frames[0]
	if f.Kind != frame.KindGraph {
		t.Fatalf("kind = %q, ожидается %q", f.Kind, frame.KindGraph)
	}
	if f.Step != 1 {
		t.Fatalf("step = %d, ожидается 1", f.Step)
	}
	data := graphData(t, f)
	if mode, _ := data["mode"].(string); mode != render.GraphModeCycles {
		t.Fatalf("mode = %q, ожидается %q", mode, render.GraphModeCycles)
	}
	if result, _ := data["result"].(string); result != "циклов нет" {
		t.Fatalf("result = %q, ожидается «циклов нет»", result)
	}
	graphExplanationHas(t, f, "циклов нет")
	// Пустой снимок честно пуст во всех полях топологии и хода.
	for _, field := range []string{"vertices", "edges", "adjacencyList", "matrix", "path", "visited"} {
		got, ok := data[field].([]any)
		if !ok || len(got) != 0 {
			t.Fatalf("кадр cycles на пустом графе: поле %s = %#v, ожидается пустой массив", field, data[field])
		}
	}
	if got := int(data["active"].(float64)); got != -1 {
		t.Fatalf("active = %d, ожидается -1 (хода нет)", got)
	}
	if got := int(data["start"].(float64)); got != -1 {
		t.Fatalf("start = %d, ожидается -1 (стартовой вершины нет)", got)
	}
	if _, _, _, isNull := graphEdgeCheckOf(t, f); !isNull {
		t.Fatalf("кадр cycles на пустом графе: edgeCheck не null")
	}
}

// TestRunGraphBlankTargetMeansAbsent — target из одних пробелов — параметр
// не задан (зеркально с фронтендом, где пустое поле не уезжает в URL):
// dfs-Run проходит как без target.
func TestRunGraphBlankTargetMeansAbsent(t *testing.T) {
	frames := doRunGraphSSE(t, graphParams(map[string]string{"target": "  "}))
	assertGraphFrames(t, frames, 4)
	if len(frames) != 17 {
		t.Fatalf("кадров = %d, ожидается 17", len(frames))
	}
}

// TestRunGraphFrameCountBound — верхняя граница потока: полный связный
// undirected-граф на лимитах (20 вершин, 100 рёбер) даёт 241 кадр —
// в пределах 2V + 2E + 2 = 242.
func TestRunGraphFrameCountBound(t *testing.T) {
	// 100 уникальных undirected-пар с u < v; вершина 0 соединена со всеми
	// (пары (0, v) идут первыми) — все 20 вершин достижимы.
	var lineEnd strings.Builder
	edges := 0
	for u := 0; u < 20 && edges < 100; u++ {
		for v := u + 1; v < 20 && edges < 100; v++ {
			if edges > 0 {
				lineEnd.WriteByte('\n')
			}
			lineEnd.WriteString(strconv.Itoa(u) + " " + strconv.Itoa(v))
			edges++
		}
	}
	if edges != 100 {
		t.Fatalf("тест утратил смысл: собрано %d рёбер вместо 100", edges)
	}

	frames := doRunGraphSSE(t, graphParams(map[string]string{
		"vertices": "20",
		"edges":    lineEnd.String(),
	}))
	assertGraphFrames(t, frames, 20)
	// 1 старт + 20 входов + 20 выходов + 200 проверок рёбер (2E).
	if len(frames) != 241 {
		t.Fatalf("кадров = %d, ожидается 241", len(frames))
	}
	if bound := 2*20 + 2*100 + 2; len(frames) > bound {
		t.Fatalf("кадров %d выше верхней границы потока %d", len(frames), bound)
	}
}

// TestRunGraphMatchesDirectRenderer — кадры эндпоинта совпадают с кадрами,
// собранными напрямую у рендерера (несвязный граф: компоненты {0,1,2} и
// {3,4}, старт в середине первой).
func TestRunGraphMatchesDirectRenderer(t *testing.T) {
	edges := []graphs.Edge{{U: 0, V: 1}, {U: 1, V: 2}, {U: 3, V: 4}}

	req := httptest.NewRequest(http.MethodGet, "/api/run/graph", nil)
	q := url.Values{
		"vertices": {"5"},
		"edges":    {"0 1\n1 2\n3 4"},
		"directed": {"false"},
		"mode":     {"dfs"},
		"start":    {"1"},
	}
	req.URL.RawQuery = q.Encode()
	resp := httptest.NewRecorder()
	NewMux().ServeHTTP(resp, req)
	assertSSE(t, resp)
	frames := readSSEFrames(t, resp)

	want, err := render.GraphDFSFrames(5, edges, false, 1)
	if err != nil {
		t.Fatalf("GraphDFSFrames неожиданная ошибка: %v", err)
	}

	if len(frames) != len(want) {
		t.Fatalf("кадров = %d, рендерер даёт %d", len(frames), len(want))
	}
	for i := range want {
		// Обе стороны прогоняем через JSON-кругосветку: снимок из потока
		// приходит как map, порядок ключей не должен влиять на сравнение.
		aw, _ := json.Marshal(toWire(t, frames[i]))
		bw, _ := json.Marshal(toWire(t, want[i]))
		if !bytes.Equal(aw, bw) {
			t.Errorf("кадр %d отличается: эндпоинт %s, рендерер %s", i, aw, bw)
		}
	}
}

// TestRunGraphValidation — плохие, отсутствующие или вне-диапазона
// параметры и лимиты отвергаются до SSE (400 с JSON-ошибкой, без потока).
func TestRunGraphValidation(t *testing.T) {
	var manyEdges strings.Builder
	for i := 0; i < 101; i++ {
		if i > 0 {
			manyEdges.WriteByte('\n')
		}
		// 101 уникальная undirected-пара на 20 вершинах: (0,v), (1,v), ...
		u := i / 10
		v := i%10 + 10
		if v <= u {
			v = u
		}
		manyEdges.WriteString(strconv.Itoa(u) + " " + strconv.Itoa(v))
	}

	tests := []struct {
		name      string
		overrides map[string]string
		remove    []string
		want      string
	}{
		{"нет mode", nil, []string{"mode"}, "параметр mode обязателен"},
		{"неизвестный mode", map[string]string{"mode": "walk"}, nil, "неизвестный режим"},
		{"нет vertices", nil, []string{"vertices"}, "параметр vertices обязателен"},
		{"vertices мусор", map[string]string{"vertices": "шесть"}, nil, "не удалось разобрать"},
		{"vertices выше лимита", map[string]string{"vertices": "21"}, nil, "от 0 до 20"},
		{"vertices отрицательное", map[string]string{"vertices": "-1"}, nil, "от 0 до 20"},
		{"edges опущен", nil, []string{"edges"}, "параметр edges обязателен"},
		{"edges одно число", map[string]string{"edges": "0"}, nil, "ровно два числа"},
		{"edges три числа", map[string]string{"edges": "0 1 2"}, nil, "ровно два числа"},
		{"edges нецелое", map[string]string{"edges": "0 x"}, nil, "не удалось разобрать"},
		{"edges вне диапазона", map[string]string{"edges": "0 4"}, nil, "вне диапазона вершин"},
		{"дубликат ребра undirected", map[string]string{"edges": "0 1\n1 0"}, nil, "дубликат ребра"},
		{"нет directed", nil, []string{"directed"}, "параметр directed обязателен"},
		{"directed единица", map[string]string{"directed": "1"}, nil, "ровно true или false"},
		{"directed с заглавной", map[string]string{"directed": "True"}, nil, "ровно true или false"},
		{"dfs без start", nil, []string{"start"}, "start обязателен"},
		{"start мусор", map[string]string{"start": "ноль"}, nil, "не удалось разобрать"},
		{"start вне диапазона", map[string]string{"start": "4"}, nil, "вне диапазона вершин"},
		{"dfs с target", map[string]string{"target": "2"}, nil, "target принимается только в режиме bfs"},
		{"cycles со start", map[string]string{"mode": "cycles", "start": "0"}, nil, "start не принимается в режиме cycles"},
		{"cycles с target", map[string]string{"mode": "cycles", "target": "0"}, []string{"start"}, "target принимается только в режиме bfs"},
		{"cycles со start и target", map[string]string{"mode": "cycles", "target": "0"}, nil, "start не принимается в режиме cycles"},
		{"start из пробелов", map[string]string{"start": "   "}, nil, "start обязателен"},
		{"cycles с target из пробелов", map[string]string{"mode": "cycles", "target": "   "}, []string{"start"}, "не реализован"},
		{"dfs на пустом графе", map[string]string{"vertices": "0", "edges": "", "start": "0"}, nil, "граф без вершин"},
		{"bfs на пустом графе", map[string]string{"mode": "bfs", "vertices": "0", "edges": "", "start": "0"}, nil, "граф без вершин"},
		{"больше 100 рёбер", map[string]string{"vertices": "20", "edges": manyEdges.String()}, nil, "не более 100 рёбер"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := graphParams(tt.overrides)
			for _, name := range tt.remove {
				params.Del(name)
			}
			assertRejectedBeforeSSE(t, doRunGraph(t, params), tt.want)
		})
	}

	t.Run("повторный параметр vertices", func(t *testing.T) {
		params := graphParams(nil)
		params.Add("vertices", "5")
		assertRejectedBeforeSSE(t, doRunGraph(t, params), "задан 2 раз")
	})
	t.Run("повторный параметр edges", func(t *testing.T) {
		params := graphParams(nil)
		params.Add("edges", "0 1")
		assertRejectedBeforeSSE(t, doRunGraph(t, params), "задан 2 раз")
	})
}

// TestRunGraphUnimplementedModes — bfs и cycles — известные режимы
// маршрута с валидными параметрами, их Run — следующие тикеты: отклонение
// до SSE с понятным сообщением, а не молчаливый прогон под видом dfs.
func TestRunGraphUnimplementedModes(t *testing.T) {
	t.Run("bfs с валидными параметрами", func(t *testing.T) {
		params := graphParams(map[string]string{"mode": "bfs", "target": "2"})
		assertRejectedBeforeSSE(t, doRunGraph(t, params), "не реализован", "bfs")
	})
	t.Run("cycles без start", func(t *testing.T) {
		params := graphParams(map[string]string{"mode": "cycles"})
		params.Del("start")
		assertRejectedBeforeSSE(t, doRunGraph(t, params), "не реализован", "cycles")
	})
}
