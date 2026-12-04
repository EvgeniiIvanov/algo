// Обработчик Run Дейкстры: вход — query-параметры vertices (1..20), edges
// (тройки «u v weight» по одной на строку; пустое значение — граф без
// рёбер), directed (true|false), обязательный start и необязательный target.
// Тонкий обработчик по шаблону handleGraph: парсинг → валидация →
// runStreaming. Все отклонения входа — отсутствующие/повторные параметры,
// неверное число полей, нецелые значения, отрицательные веса, дубликаты,
// неверные индексы и превышение лимитов — отвергаются до начала SSE
// (400 вместо частично начатого потока).
package server

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/EvgeniiIvanov/algo/algorithms/graphs"
	"github.com/EvgeniiIvanov/algo/visual/frame"
	"github.com/EvgeniiIvanov/algo/visual/render"
)

// Лимиты визуального Run Дейкстры — safety bounds обозримого кадра и потока
// кадров (спека: верхняя граница 3A+4, где A — суммарное число записей
// взвешенного списка смежности). Это границы визуализации, не библиотеки.
const (
	minDijkstraVertices = 1
	maxDijkstraVertices = 20
	maxDijkstraEdges    = 100
	dijkstraWeightMin   = 0
	dijkstraWeightMax   = 1000
)

// dijkstraRunInput — валидированный вход Run Дейкстры: граф строится после
// отклонения всего недопустимого.
type dijkstraRunInput struct {
	vertices int
	edges    []graphs.WeightedEdge
	directed bool
	start    int
	target   int // -1 — цель не задана
}

// handleDijkstra — Run Дейкстры: на выходе SSE-поток кадров kind="dijkstra"
// (исходный кадр + кадр на событие + финальный кадр с путём/итогом).
func handleDijkstra(w http.ResponseWriter, r *http.Request) {
	in, err := parseDijkstraInput(r)
	if err != nil {
		writeError(w, err)
		return
	}

	// Кадры собираем до начала SSE: ошибка рендерера обязана стать обычным
	// 400-ответом, а не молча оборвать уже начатый поток. Поток ограничен
	// 3A+4 кадрами, поэтому предвычисление дёшево.
	frames, err := render.DijkstraFrames(in.vertices, in.edges, in.directed, in.start, in.target)
	if err != nil {
		writeError(w, fmt.Errorf("рендерер Дейкстры отклонил вход: %w", err))
		return
	}

	runStreaming(w, r, func(emit func(frame.Frame)) {
		for _, f := range frames {
			emit(f)
		}
	})
}

// parseDijkstraInput — разбирает и валидирует все параметры маршрута
// Дейкстры до Run: vertices (целое 1..20), directed (ровно true|false),
// edges (тройки «u v weight» по одной на строке, пустая строка — граф без
// рёбер; не более 100 рёбер, веса 0..1000), start (обязателен) и target
// (необязателен). Повторный параметр — ошибка. Дубликаты рёбер отклоняются
// с учётом режима.
func parseDijkstraInput(r *http.Request) (*dijkstraRunInput, error) {
	q := r.URL.Query()

	vertices, err := parseDijkstraVertices(q)
	if err != nil {
		return nil, err
	}
	directed, err := parseDijkstraDirected(q)
	if err != nil {
		return nil, err
	}
	edges, err := parseDijkstraEdges(q, vertices, directed)
	if err != nil {
		return nil, err
	}
	start, target, err := parseDijkstraStartTarget(q, vertices)
	if err != nil {
		return nil, err
	}
	return &dijkstraRunInput{
		vertices: vertices,
		edges:    edges,
		directed: directed,
		start:    start,
		target:   target,
	}, nil
}

// parseDijkstraVertices — число вершин: целое в визуальном диапазоне 1..20.
func parseDijkstraVertices(q url.Values) (int, error) {
	raw, present, err := querySingle(q, "vertices")
	if err != nil {
		return 0, err
	}
	if !present {
		return 0, fmt.Errorf("параметр vertices обязателен: число вершин графа, например vertices=5")
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("не удалось разобрать %q как целое число: vertices — одно целое число", raw)
	}
	if n < minDijkstraVertices || n > maxDijkstraVertices {
		return 0, fmt.Errorf("vertices должна быть от %d до %d, получено %d", minDijkstraVertices, maxDijkstraVertices, n)
	}
	return n, nil
}

// parseDijkstraDirected — режим графа: ровно true или false, без синонимов.
func parseDijkstraDirected(q url.Values) (bool, error) {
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

// parseDijkstraEdges — список рёбер: тройки «u v weight» по одной на строку
// (URL-кодированный перевод строки); пустые строки игнорируются, пустое
// значение параметра — граф без рёбер (изолированные вершины). Вершины —
// целые в диапазоне 0..vertices-1, вес — целое 0..1000. Дубликат
// отклоняется с учётом режима (в undirected (u,v) и (v,u) — одно ребро,
// в directed — разные). Рёбер — не более 100.
func parseDijkstraEdges(q url.Values, vertices int, directed bool) ([]graphs.WeightedEdge, error) {
	raw, present, err := querySingle(q, "edges")
	if err != nil {
		return nil, err
	}
	if !present {
		return nil, fmt.Errorf("параметр edges обязателен: тройки «u v weight» по одной на строку, например «0 1 5»; пустая строка — граф без рёбер")
	}

	seen := map[graphs.WeightedEdge]bool{}
	var edges []graphs.WeightedEdge
	for i, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue // пустая строка — не ребро
		}
		if len(fields) != 3 {
			return nil, fmt.Errorf("строка %d: ожидается ровно три числа «u v weight», получено %q", i+1, line)
		}
		u, err := strconv.Atoi(fields[0])
		if err != nil {
			return nil, fmt.Errorf("строка %d: не удалось разобрать %q как целое число: ребро — тройка целых «u v weight»", i+1, fields[0])
		}
		v, err := strconv.Atoi(fields[1])
		if err != nil {
			return nil, fmt.Errorf("строка %d: не удалось разобрать %q как целое число: ребро — тройка целых «u v weight»", i+1, fields[1])
		}
		weight, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, fmt.Errorf("строка %d: не удалось разобрать %q как целое число: weight — одно целое число", i+1, fields[2])
		}
		if u < 0 || u >= vertices || v < 0 || v >= vertices {
			return nil, fmt.Errorf("строка %d: ребро (%d %d) вне диапазона вершин 0..%d", i+1, u, v, vertices-1)
		}
		if weight < dijkstraWeightMin || weight > dijkstraWeightMax {
			return nil, fmt.Errorf("строка %d: вес %d вне диапазона %d..%d (отрицательные веса недопустимы для Дейкстры)", i+1, weight, dijkstraWeightMin, dijkstraWeightMax)
		}
		if len(edges) == maxDijkstraEdges {
			return nil, fmt.Errorf("рёбер больше %d: первая лишняя пара — на строке %d; разрешено не более %d рёбер", maxDijkstraEdges, i+1, maxDijkstraEdges)
		}
		// Дубликат — с учётом режима графа (семантика библиотеки
		// ErrDuplicateEdge): в undirected порядок пары не различается.
		// Вес в ключ не входит: ребро с другим весом — тот же дубликат.
		key := graphs.WeightedEdge{U: u, V: v}
		if !directed && u > v {
			key = graphs.WeightedEdge{U: v, V: u}
		}
		if seen[key] {
			return nil, fmt.Errorf("строка %d: дубликат ребра (%d %d) — в undirected (u, v) и (v, u) одно и то же ребро, в directed противоположные направления — разные рёбра", i+1, u, v)
		}
		seen[key] = true
		edges = append(edges, graphs.WeightedEdge{U: u, V: v, Weight: int64(weight)})
	}
	return edges, nil
}

// parseDijkstraStartTarget — обязательный start и необязательный target:
// оба — существующие вершины 0..vertices-1. Значение из одних пробелов —
// параметр не задан (зеркально с фронтендом, где пустое поле не уезжает в
// URL); грамматика разбора чисел от этого не меняется.
func parseDijkstraStartTarget(q url.Values, vertices int) (int, int, error) {
	startRaw, startPresent, err := querySingle(q, "start")
	if err != nil {
		return 0, 0, err
	}
	targetRaw, targetPresent, err := querySingle(q, "target")
	if err != nil {
		return 0, 0, err
	}
	if startPresent && strings.TrimSpace(startRaw) == "" {
		startPresent = false
	}
	if targetPresent && strings.TrimSpace(targetRaw) == "" {
		targetPresent = false
	}

	if !startPresent {
		return 0, 0, fmt.Errorf("параметр start обязателен: стартовая вершина в диапазоне 0..%d", vertices-1)
	}
	start, err := strconv.Atoi(startRaw)
	if err != nil {
		return 0, 0, fmt.Errorf("не удалось разобрать %q как целое число: start — одно целое число", startRaw)
	}
	if start < 0 || start >= vertices {
		return 0, 0, fmt.Errorf("start %d вне диапазона вершин 0..%d", start, vertices-1)
	}

	target := -1
	if targetPresent {
		target, err = strconv.Atoi(targetRaw)
		if err != nil {
			return 0, 0, fmt.Errorf("не удалось разобрать %q как целое число: target — одно целое число", targetRaw)
		}
		if target < 0 || target >= vertices {
			return 0, 0, fmt.Errorf("target %d вне диапазона вершин 0..%d", target, vertices-1)
		}
	}
	return start, target, nil
}
