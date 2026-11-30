// Обработчик Run графа: вход — query-параметры vertices (число вершин),
// edges (пары «u v» по одной на строку), directed (true|false), mode
// (dfs|bfs|cycles), start и target. Тонкий обработчик по шаблону
// handleTrie: парсинг → валидация → runStreaming. Все отклонения входа —
// неизвестный режим, нецелые и вне-диапазона значения, отсутствующие и
// лишние параметры, дубликаты рёбер, превышение лимитов — отвергаются
// до начала SSE (400 вместо частично начатого потока).
package server

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/EvgeniiIvanov/algo/algorithms/graphs"
	"github.com/EvgeniiIvanov/algo/visual/frame"
	"github.com/EvgeniiIvanov/algo/visual/render"
)

// Лимиты визуального Run графа — safety bounds обозримого кадра и потока
// кадров (спека: верхняя граница 2V + 2E + 2, при лимитах ≤ 242). Лимиты
// только для визуализации: библиотечный graphs им не ограничен.
const (
	maxGraphVertices = 20
	maxGraphEdges    = 100
)

// graphRunInput — валидированный вход Run графа: построение графа и
// выбор режима делаются после отклонения всего недопустимого.
type graphRunInput struct {
	vertices int
	edges    []graphs.Edge
	directed bool
	mode     string
	start    int // осмыслен только для dfs/bfs
	target   int // цель bfs; -1 — не задан
}

// handleGraph — Run графа: на выходе SSE-поток кадров kind="graph"
// (исходный кадр + кадр на каждое событие алгоритма).
func handleGraph(w http.ResponseWriter, r *http.Request) {
	in, err := parseGraphInput(r)
	if err != nil {
		writeError(w, err)
		return
	}

	switch in.mode {
	case render.GraphModeDFS:
		runStreaming(w, r, func(emit func(frame.Frame)) {
			// Вход валидирован до Run: ошибка рендерера здесь — защитный
			// инвариантный fallback, известными входами недостижима.
			if err := render.GraphDFSRun(in.vertices, in.edges, in.directed, in.start, emit); err != nil {
				log.Printf("вход прошёл валидацию, но рендерер его отклонил: %v", err)
			}
		})
	case render.GraphModeBFS:
		runStreaming(w, r, func(emit func(frame.Frame)) {
			if err := render.GraphBFSRun(in.vertices, in.edges, in.directed, in.start, in.target, emit); err != nil {
				log.Printf("вход прошёл валидацию, но рендерер его отклонил: %v", err)
			}
		})
	case render.GraphModeCycles:
		// Поиск циклов реализован пока только для пустого графа (спека:
		// валидный Run с результатом «циклов нет»); непустой вход —
		// тикет 48, отклоняется до SSE.
		if in.vertices != 0 {
			writeError(w, fmt.Errorf("режим %q ещё не реализован: поиск циклов — тикет 48, пока визуализируется только пустой граф", in.mode))
			return
		}
		runStreaming(w, r, func(emit func(frame.Frame)) {
			render.GraphCyclesEmptyRun(in.directed, emit)
		})
	}
}

// parseGraphInput — разбирает и валидирует все параметры маршрута графа
// до Run: mode (ровно dfs|bfs|cycles), vertices (целое 0..20), directed
// (ровно true|false), edges (пары «u v» по одной на строку, пустая строка —
// граф без рёбер; не более 100 рёбер), start (обязателен для dfs/bfs,
// запрещён в cycles) и target (необязателен, только bfs). Повторный
// параметр — ошибка. Дубликаты рёбер отклоняются с учётом режима.
func parseGraphInput(r *http.Request) (*graphRunInput, error) {
	q := r.URL.Query()

	mode, err := parseGraphMode(q)
	if err != nil {
		return nil, err
	}
	vertices, err := parseGraphVertices(q)
	if err != nil {
		return nil, err
	}
	directed, err := parseGraphDirected(q)
	if err != nil {
		return nil, err
	}
	edges, err := parseGraphEdges(q, vertices, directed)
	if err != nil {
		return nil, err
	}

	in := &graphRunInput{
		vertices: vertices,
		edges:    edges,
		directed: directed,
		mode:     mode,
		target:   -1, // цель не задана; parseGraphStartTarget задаёт её только для bfs
	}
	if err := parseGraphStartTarget(q, in); err != nil {
		return nil, err
	}
	return in, nil
}

// querySingle — значение параметра, заданного ровно один раз: второе
// возвращаемое значение — был ли параметр вообще. Повторный параметр —
// ошибка, как у маршрута Trie.
func querySingle(q url.Values, name string) (string, bool, error) {
	vs, ok := q[name]
	if !ok {
		return "", false, nil
	}
	if len(vs) != 1 {
		return "", true, fmt.Errorf("параметр %s задан %d раз: ожидается один параметр %s", name, len(vs), name)
	}
	return vs[0], true, nil
}

// parseGraphMode — режим Run: ровно dfs, bfs или cycles.
func parseGraphMode(q url.Values) (string, error) {
	raw, present, err := querySingle(q, "mode")
	if err != nil {
		return "", err
	}
	if !present {
		return "", fmt.Errorf("параметр mode обязателен: режим — dfs, bfs или cycles")
	}
	switch raw {
	case render.GraphModeDFS, render.GraphModeBFS, render.GraphModeCycles:
		return raw, nil
	}
	return "", fmt.Errorf("неизвестный режим %q: ожидается dfs, bfs или cycles", raw)
}

// parseGraphVertices — число вершин: целое в визуальном диапазоне 0..20
// (0 — пустой граф).
func parseGraphVertices(q url.Values) (int, error) {
	raw, present, err := querySingle(q, "vertices")
	if err != nil {
		return 0, err
	}
	if !present {
		return 0, fmt.Errorf("параметр vertices обязателен: число вершин графа, например vertices=6")
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("не удалось разобрать %q как целое число: vertices — одно целое число", raw)
	}
	if n < 0 || n > maxGraphVertices {
		return 0, fmt.Errorf("vertices должна быть от 0 до %d, получено %d", maxGraphVertices, n)
	}
	return n, nil
}

// parseGraphDirected — режим графа: ровно true или false, без синонимов.
func parseGraphDirected(q url.Values) (bool, error) {
	raw, present, err := querySingle(q, "directed")
	if err != nil {
		return false, err
	}
	if !present {
		return false, fmt.Errorf("параметр directed обязателен: true — ориентированный граф, false — неориентированный")
	}
	switch raw {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, fmt.Errorf("параметр directed должен быть ровно true или false, получено %q", raw)
}

// parseGraphEdges — список рёбер: пары «u v» по одной на строку (URL-
// кодированный перевод строки); пустые строки игнорируются, пустое
// значение параметра — граф без рёбер (изолированные вершины). Каждая
// вершина пары — целое в диапазоне 0..vertices-1; дубликат отклоняется
// с учётом режима (в undirected (u,v) и (v,u) — одно и то же ребро,
// в directed — разные). Рёбер — не более 100.
func parseGraphEdges(q url.Values, vertices int, directed bool) ([]graphs.Edge, error) {
	raw, present, err := querySingle(q, "edges")
	if err != nil {
		return nil, err
	}
	if !present {
		return nil, fmt.Errorf("параметр edges обязателен: пары вершин «u v» по одной на строку, например «0 1»; пустая строка — граф без рёбер")
	}

	seen := map[graphs.Edge]bool{}
	var edges []graphs.Edge
	for i, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue // пустая строка — не ребро
		}
		if len(fields) != 2 {
			return nil, fmt.Errorf("строка %d: ожидается ровно два числа «u v», получено %q", i+1, line)
		}
		u, err := strconv.Atoi(fields[0])
		if err != nil {
			return nil, fmt.Errorf("строка %d: не удалось разобрать %q как целое число: ребро — пара целых «u v»", i+1, fields[0])
		}
		v, err := strconv.Atoi(fields[1])
		if err != nil {
			return nil, fmt.Errorf("строка %d: не удалось разобрать %q как целое число: ребро — пара целых «u v»", i+1, fields[1])
		}
		if u < 0 || u >= vertices || v < 0 || v >= vertices {
			return nil, fmt.Errorf("строка %d: ребро (%d %d) вне диапазона вершин 0..%d", i+1, u, v, vertices-1)
		}
		if len(edges) == maxGraphEdges {
			return nil, fmt.Errorf("рёбер больше %d: первая лишняя пара — на строке %d; разрешено не более %d рёбер", maxGraphEdges, i+1, maxGraphEdges)
		}
		// Дубликат — с учётом режима графа (семантика библиотеки
		// ErrDuplicateEdge): в undirected порядок пары не различается.
		key := graphs.Edge{U: u, V: v}
		if !directed && u > v {
			key = graphs.Edge{U: v, V: u}
		}
		if seen[key] {
			return nil, fmt.Errorf("строка %d: дубликат ребра (%d %d) — в undirected (u, v) и (v, u) одно и то же ребро, в directed противоположные направления — разные рёбра", i+1, u, v)
		}
		seen[key] = true
		edges = append(edges, graphs.Edge{U: u, V: v})
	}
	return edges, nil
}

// parseGraphStartTarget — параметры start и target по режиму: start
// обязателен для dfs/bfs (в диапазоне 0..vertices-1) и запрещён в cycles;
// target необязателен и допустим только в bfs. Значение из одних пробелов —
// параметр не задан (зеркально с фронтендом, где пустое поле не уезжает в
// URL); грамматика разбора чисел от этого не меняется.
func parseGraphStartTarget(q url.Values, in *graphRunInput) error {
	startRaw, startPresent, err := querySingle(q, "start")
	if err != nil {
		return err
	}
	targetRaw, targetPresent, err := querySingle(q, "target")
	if err != nil {
		return err
	}
	if startPresent && strings.TrimSpace(startRaw) == "" {
		startPresent = false
	}
	if targetPresent && strings.TrimSpace(targetRaw) == "" {
		targetPresent = false
	}

	switch in.mode {
	case render.GraphModeDFS, render.GraphModeBFS:
		// Обходу не с чего начаться на пустом графе: обязательный start
		// не существует — отклоняем до SSE.
		if in.vertices == 0 {
			return fmt.Errorf("граф без вершин: обходу %s не с чего начаться — параметр start не существует", in.mode)
		}
		if !startPresent {
			return fmt.Errorf("параметр start обязателен для режима %s: стартовая вершина в диапазоне 0..%d", in.mode, in.vertices-1)
		}
		start, err := strconv.Atoi(startRaw)
		if err != nil {
			return fmt.Errorf("не удалось разобрать %q как целое число: start — одно целое число", startRaw)
		}
		if start < 0 || start >= in.vertices {
			return fmt.Errorf("start %d вне диапазона вершин 0..%d", start, in.vertices-1)
		}
		in.start = start
	default: // cycles
		if startPresent {
			return fmt.Errorf("параметр start не принимается в режиме cycles: сканирование начинается с наименьшей непосещённой вершины")
		}
	}

	if targetPresent {
		if in.mode != render.GraphModeBFS {
			return fmt.Errorf("параметр target принимается только в режиме bfs (передан в режиме %s)", in.mode)
		}
		target, err := strconv.Atoi(targetRaw)
		if err != nil {
			return fmt.Errorf("не удалось разобрать %q как целое число: target — одно целое число", targetRaw)
		}
		if target < 0 || target >= in.vertices {
			return fmt.Errorf("target %d вне диапазона вершин 0..%d", target, in.vertices-1)
		}
		in.target = target
	}
	return nil
}
