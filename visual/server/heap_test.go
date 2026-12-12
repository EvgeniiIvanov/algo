// Тесты шва 2 для маршрута /api/run/heap (см. docs/SPEC.md): вход →
// SSE-поток → последовательность кадров kind="heap". Покрываются известный
// сценарий вставок и извлечений до пустоты, пустой сценарий и пустая куча,
// границы числового диапазона, верхняя граница потока и отклонение плохих
// параметров и лимитов до SSE.
package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/EvgeniiIvanov/algo/algorithms/structures"
	"github.com/EvgeniiIvanov/algo/visual/frame"
	"github.com/EvgeniiIvanov/algo/visual/render"
)

// heapPhases — закрытое множество фаз операции в кадре.
var heapPhases = map[string]bool{
	"":                       true,
	render.HeapPhasePush:     true,
	render.HeapPhaseSiftUp:   true,
	render.HeapPhaseSiftDown: true,
	render.HeapPhasePop:      true,
}

// doRunHeap — запрос Run кучи с готовыми query-параметрами.
func doRunHeap(t *testing.T, params url.Values) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/api/run/heap?"+params.Encode(), nil)
	resp := httptest.NewRecorder()
	NewMux().ServeHTTP(resp, req)
	return resp
}

// heapParams — параметры известного валидного запроса; переопределения
// через Set (пустая строка — настоящее пустое значение параметра).
func heapParams(overrides map[string]string) url.Values {
	params := url.Values{"items": {"5 1\n3 2\n8 3\n1 4\n4 5"}}
	for k, v := range overrides {
		params.Set(k, v)
	}
	return params
}

// doRunHeapSSE — успешный Run: базовые проверки SSE-ответа + кадры.
func doRunHeapSSE(t *testing.T, params url.Values) []frame.Frame {
	t.Helper()

	resp := doRunHeap(t, params)
	assertSSE(t, resp)
	return readSSEFrames(t, resp)
}

// heapData — снимок кучи кадра после JSON-круговетки (map).
func heapData(t *testing.T, f frame.Frame) map[string]any {
	t.Helper()

	data, ok := f.Data.(map[string]any)
	if !ok {
		t.Fatalf("кадр шага %d: data не является снимком: %#v", f.Step, f.Data)
	}
	return data
}

// heapNum — целое число снимка (JSON-число приходит как float64).
func heapNum(t *testing.T, f frame.Frame, value any, field string) int {
	t.Helper()

	n, ok := value.(float64)
	if !ok || n != float64(int(n)) {
		t.Fatalf("кадр шага %d: поле %s не целое число: %#v", f.Step, field, value)
	}
	return int(n)
}

// heapItemPair — индекс и пара элемента/узла снимка.
func heapItemPair(t *testing.T, f frame.Frame, raw any, field string) (int, int, int) {
	t.Helper()

	m, ok := raw.(map[string]any)
	if !ok {
		t.Fatalf("кадр шага %d: %s не объект: %#v", f.Step, field, raw)
	}
	index := heapNum(t, f, m["index"], field+".index")
	priority := heapNum(t, f, m["priority"], field+".priority")
	value := heapNum(t, f, m["value"], field+".value")
	return index, priority, value
}

// assertHeapFrames — общий прогон последовательности кадров: шаги с 1
// по порядку и контрактные проверки каждого кадра.
func assertHeapFrames(t *testing.T, frames []frame.Frame) {
	t.Helper()

	for i, f := range frames {
		if f.Step != i+1 {
			t.Fatalf("кадр %d: step = %d, ожидается %d", i, f.Step, i+1)
		}
		assertHeapFrame(t, f)
	}
}

// assertHeapFrame — контрактные проверки одного кадра kind="heap": полный
// набор полей, соответствие массива и дерева, валидные индексы и формы
// compare/swap/extracted, непустое пояснение.
func assertHeapFrame(t *testing.T, f frame.Frame) {
	t.Helper()

	if f.Kind != frame.KindHeap {
		t.Fatalf("кадр шага %d: kind = %q, ожидается %q", f.Step, f.Kind, frame.KindHeap)
	}
	if f.Explanation == "" {
		t.Fatalf("кадр шага %d: пустое пояснение", f.Step)
	}
	data := heapData(t, f)

	for _, key := range []string{"items", "tree", "active", "phase", "compare", "swap", "extracted", "operation"} {
		if _, has := data[key]; !has {
			t.Fatalf("кадр шага %d: в снимке нет поля %q", f.Step, key)
		}
	}

	rawItems, ok := data["items"].([]any)
	if !ok {
		t.Fatalf("кадр шага %d: items не массив: %#v", f.Step, data["items"])
	}
	type pair struct{ priority, value int }
	items := make([]pair, len(rawItems))
	for i, raw := range rawItems {
		index, priority, value := heapItemPair(t, f, raw, fmt.Sprintf("items[%d]", i))
		if index != i {
			t.Fatalf("кадр шага %d: items[%d].index = %d, ожидается %d", f.Step, i, index, i)
		}
		items[i] = pair{priority: priority, value: value}
	}

	rawTree, ok := data["tree"].([]any)
	if !ok || len(rawTree) != len(items) {
		t.Fatalf("кадр шага %d: tree = %#v, ожидается массив из %d узлов", f.Step, data["tree"], len(items))
	}
	for i, raw := range rawTree {
		m, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: tree[%d] не объект: %#v", f.Step, i, raw)
		}
		index, priority, value := heapItemPair(t, f, m, fmt.Sprintf("tree[%d]", i))
		if index != i || priority != items[i].priority || value != items[i].value {
			t.Fatalf("кадр шага %d: tree[%d] = (%d, %d, %d) не совпадает с items[%d] = %v",
				f.Step, i, index, priority, value, i, items[i])
		}
		wantParent := -1
		if i > 0 {
			wantParent = (i - 1) / 2
		}
		if got := heapNum(t, f, m["parent"], fmt.Sprintf("tree[%d].parent", i)); got != wantParent {
			t.Fatalf("кадр шага %d: tree[%d].parent = %d, ожидается %d", f.Step, i, got, wantParent)
		}
		wantLeft := -1
		if 2*i+1 < len(items) {
			wantLeft = 2*i + 1
		}
		if got := heapNum(t, f, m["left"], fmt.Sprintf("tree[%d].left", i)); got != wantLeft {
			t.Fatalf("кадр шага %d: tree[%d].left = %d, ожидается %d", f.Step, i, got, wantLeft)
		}
		wantRight := -1
		if 2*i+2 < len(items) {
			wantRight = 2*i + 2
		}
		if got := heapNum(t, f, m["right"], fmt.Sprintf("tree[%d].right", i)); got != wantRight {
			t.Fatalf("кадр шага %d: tree[%d].right = %d, ожидается %d", f.Step, i, got, wantRight)
		}
		wantDepth := 0
		for p := i; p > 0; p = (p - 1) / 2 {
			wantDepth++
		}
		if got := heapNum(t, f, m["depth"], fmt.Sprintf("tree[%d].depth", i)); got != wantDepth {
			t.Fatalf("кадр шага %d: tree[%d].depth = %d, ожидается %d", f.Step, i, got, wantDepth)
		}
	}

	active := heapNum(t, f, data["active"], "active")
	if active != -1 && (active < 0 || active >= len(items)) {
		t.Fatalf("кадр шага %d: active = %d вне диапазона (-1 или 0..%d)", f.Step, active, len(items)-1)
	}
	phase, _ := data["phase"].(string)
	if !heapPhases[phase] {
		t.Fatalf("кадр шага %d: phase = %q вне закрытого множества", f.Step, phase)
	}

	if raw := data["compare"]; raw != nil {
		m, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: compare не объект: %#v", f.Step, raw)
		}
		a := heapNum(t, f, m["a"], "compare.a")
		b := heapNum(t, f, m["b"], "compare.b")
		if a < 0 || a >= len(items) || b < 0 || b >= len(items) {
			t.Fatalf("кадр шага %d: compare индексы %d/%d вне массива", f.Step, a, b)
		}
		itemA, ok := m["itemA"].(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: compare.itemA не объект", f.Step)
		}
		itemB, ok := m["itemB"].(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: compare.itemB не объект", f.Step)
		}
		pa := pair{priority: heapNum(t, f, itemA["priority"], "compare.itemA.priority"), value: heapNum(t, f, itemA["value"], "compare.itemA.value")}
		pb := pair{priority: heapNum(t, f, itemB["priority"], "compare.itemB.priority"), value: heapNum(t, f, itemB["value"], "compare.itemB.value")}
		if items[a] != pa || items[b] != pb {
			t.Fatalf("кадр шага %d: compare не совпадает с элементами массива: %v/%v vs %v/%v", f.Step, pa, pb, items[a], items[b])
		}
		if _, ok := m["less"].(bool); !ok {
			t.Fatalf("кадр шага %d: compare.less не булев", f.Step)
		}
	}

	if raw := data["swap"]; raw != nil {
		m, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: swap не объект: %#v", f.Step, raw)
		}
		a := heapNum(t, f, m["a"], "swap.a")
		b := heapNum(t, f, m["b"], "swap.b")
		if a < 0 || a >= len(items) || b < 0 || b >= len(items) {
			t.Fatalf("кадр шага %d: swap индексы %d/%d вне массива", f.Step, a, b)
		}
		itemA, ok := m["itemA"].(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: swap.itemA не объект", f.Step)
		}
		itemB, ok := m["itemB"].(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: swap.itemB не объект", f.Step)
		}
		pa := pair{priority: heapNum(t, f, itemA["priority"], "swap.itemA.priority"), value: heapNum(t, f, itemA["value"], "swap.itemA.value")}
		pb := pair{priority: heapNum(t, f, itemB["priority"], "swap.itemB.priority"), value: heapNum(t, f, itemB["value"], "swap.itemB.value")}
		// Снимок обмена — состояние после обмена: значения переехали местами.
		if items[a] != pb || items[b] != pa {
			t.Fatalf("кадр шага %d: swap не отражает обмен: items[%d]=%v, items[%d]=%v; событие %v/%v", f.Step, a, items[a], b, items[b], pa, pb)
		}
	}

	if raw := data["extracted"]; raw != nil {
		m, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: extracted не объект: %#v", f.Step, raw)
		}
		_ = heapNum(t, f, m["priority"], "extracted.priority")
		_ = heapNum(t, f, m["value"], "extracted.value")
	}

	if _, ok := data["operation"].(string); !ok {
		t.Fatalf("кадр шага %d: operation не строка: %#v", f.Step, data["operation"])
	}
}

// heapExtractedOf — извлечённый минимум кадра: пара и признак наличия.
func heapExtractedOf(t *testing.T, f frame.Frame) (priority, value int, ok bool) {
	t.Helper()

	raw := heapData(t, f)["extracted"]
	if raw == nil {
		return 0, 0, false
	}
	m := raw.(map[string]any)
	return heapNum(t, f, m["priority"], "extracted.priority"),
		heapNum(t, f, m["value"], "extracted.value"), true
}

// heapPhaseOf — фаза операции кадра.
func heapPhaseOf(t *testing.T, f frame.Frame) string {
	t.Helper()

	phase, _ := heapData(t, f)["phase"].(string)
	return phase
}

// heapActiveOf — активный индекс шага кадра.
func heapActiveOf(t *testing.T, f frame.Frame) int {
	t.Helper()

	return heapNum(t, f, heapData(t, f)["active"], "active")
}

// heapCompareOf — payload сравнения кадра и признак наличия: nil — шаг без
// сравнения, неверная форма — ошибка теста вместо panic.
func heapCompareOf(t *testing.T, f frame.Frame) (map[string]any, bool) {
	t.Helper()

	raw := heapData(t, f)["compare"]
	if raw == nil {
		return nil, false
	}
	m, ok := raw.(map[string]any)
	if !ok {
		t.Fatalf("кадр шага %d: compare не объект: %#v", f.Step, raw)
	}
	return m, true
}

// TestRunHeapSequence — известный сценарий: вставки по порядку ввода, затем
// извлечения минимума до пустоты. Проверяются исходный кадр, вставка,
// sift up, сравнение, обмен, последовательность извлечений и пустой финал.
func TestRunHeapSequence(t *testing.T) {
	frames := doRunHeapSSE(t, heapParams(nil))
	assertHeapFrames(t, frames)
	if len(frames) != 35 {
		t.Fatalf("кадров = %d, ожидается 35", len(frames))
	}

	// Исходный кадр: честно пустая куча без активного шага.
	start := frames[0]
	startData := heapData(t, start)
	if got := startData["items"].([]any); len(got) != 0 {
		t.Fatalf("исходный кадр: items = %v, ожидается пустой", got)
	}
	if got := startData["tree"].([]any); len(got) != 0 {
		t.Fatalf("исходный кадр: tree = %v, ожидается пустое", got)
	}
	if got := startData["active"].(float64); got != -1 {
		t.Fatalf("исходный кадр: active = %v, ожидается -1", got)
	}
	if phase := heapPhaseOf(t, start); phase != "" {
		t.Fatalf("исходный кадр: phase = %q, ожидается пустая", phase)
	}
	if _, _, ok := heapExtractedOf(t, start); ok {
		t.Fatalf("исходный кадр: extracted задан, ожидается null")
	}
	if op, _ := startData["operation"].(string); op != "" {
		t.Fatalf("исходный кадр: operation = %q, ожидается пустая строка", op)
	}
	if !strings.Contains(start.Explanation, "Min-куча") || !strings.Contains(start.Explanation, "5") {
		t.Fatalf("исходный кадр: пояснение = %q, ожидается упоминание Min-кучи и числа элементов", start.Explanation)
	}

	// Первая вставка: пара в конце массива, корень без sift up.
	push := frames[1]
	if phase := heapPhaseOf(t, push); phase != render.HeapPhasePush {
		t.Fatalf("кадр шага 2: phase = %q, ожидается push", phase)
	}
	if index, priority, value := heapItemPair(t, push, heapData(t, push)["items"].([]any)[0], "items[0]"); index != 0 || priority != 5 || value != 1 {
		t.Fatalf("кадр шага 2: items[0] = (%d, %d, %d), ожидается (0, 5, 1)", index, priority, value)
	}

	// Вторая вставка делает sift up: сравнение 1/0 и обмен — ребёнок
	// поднимается, массив в кадре обмена уже обновлён.
	assertHeapFrame(t, frames[2])
	if phase := heapPhaseOf(t, frames[3]); phase != render.HeapPhaseSiftUp {
		t.Fatalf("кадр шага 4: phase = %q, ожидается sift-up", phase)
	}
	compare, ok := heapCompareOf(t, frames[4])
	if !ok {
		t.Fatalf("кадр шага 5: compare отсутствует, ожидается сравнение sift-up")
	}
	if a, b := heapNum(t, frames[4], compare["a"], "compare.a"), heapNum(t, frames[4], compare["b"], "compare.b"); a != 1 || b != 0 || compare["less"] != true {
		t.Fatalf("кадр шага 5: compare = %v, ожидается A=1, B=0, less=true", compare)
	}
	// На sift-up сравнении активен элемент A — тот, который поднимается.
	if active := heapActiveOf(t, frames[4]); active != 1 {
		t.Fatalf("кадр шага 5: active = %d, ожидается 1 (A сравнения sift-up)", active)
	}
	swap := heapData(t, frames[5])["swap"].(map[string]any)
	if a, b := int(swap["a"].(float64)), int(swap["b"].(float64)); a != 1 || b != 0 {
		t.Fatalf("кадр шага 6: swap = %v, ожидается A=1, B=0", swap)
	}
	// После sift-up обмена активен B — новое место поднятого элемента.
	if active := heapActiveOf(t, frames[5]); active != 0 {
		t.Fatalf("кадр шага 6: active = %d, ожидается 0 (B обмена sift-up)", active)
	}
	if _, priority, value := heapItemPair(t, frames[5], heapData(t, frames[5])["items"].([]any)[0], "items[0]"); priority != 3 || value != 2 {
		t.Fatalf("кадр шага 6: корень после обмена = (%d, %d), ожидается (3, 2)", priority, value)
	}

	// Первое извлечение (шаги 19–24) запускает sift down: сначала
	// сравниваются дети корня, затем выбранный ребёнок — с родителем.
	// A сравнения детей — правый ребёнок, B — левый; в этой ветке меньшим
	// остаётся левый ребёнок (less=false), он и активен.
	childCompare := frames[20]
	if phase := heapPhaseOf(t, childCompare); phase != render.HeapPhaseSiftDown {
		t.Fatalf("кадр шага 21: phase = %q, ожидается sift-down", phase)
	}
	compareChildren, ok := heapCompareOf(t, childCompare)
	if !ok {
		t.Fatalf("кадр шага 21: compare отсутствует, ожидается сравнение детей")
	}
	if a, b := heapNum(t, childCompare, compareChildren["a"], "compare.a"), heapNum(t, childCompare, compareChildren["b"], "compare.b"); a != 2 || b != 1 || compareChildren["less"] != false {
		t.Fatalf("кадр шага 21: compare детей = %v, ожидается A=2 (правый), B=1 (левый), less=false", compareChildren)
	}
	if active := heapActiveOf(t, childCompare); active != 1 {
		t.Fatalf("кадр шага 21: active = %d, ожидается 1 (выбранный левый ребёнок B)", active)
	}
	for _, substring := range []string{"правый", "не меньше левого", "меньшим остаётся левый"} {
		if !strings.Contains(childCompare.Explanation, substring) {
			t.Fatalf("кадр шага 21: пояснение = %q, ожидается упоминание %q", childCompare.Explanation, substring)
		}
	}

	// Сравнение выбранного ребёнка с родителем: A — ребёнок, B — родитель;
	// активен родитель B, который будет опущен обменом.
	parentCompare := frames[21]
	if phase := heapPhaseOf(t, parentCompare); phase != render.HeapPhaseSiftDown {
		t.Fatalf("кадр шага 22: phase = %q, ожидается sift-down", phase)
	}
	compareParent, ok := heapCompareOf(t, parentCompare)
	if !ok {
		t.Fatalf("кадр шага 22: compare отсутствует, ожидается сравнение с родителем")
	}
	if a, b := heapNum(t, parentCompare, compareParent["a"], "compare.a"), heapNum(t, parentCompare, compareParent["b"], "compare.b"); a != 1 || b != 0 || compareParent["less"] != true {
		t.Fatalf("кадр шага 22: compare родителя = %v, ожидается A=1 (ребёнок), B=0 (родитель), less=true", compareParent)
	}
	if active := heapActiveOf(t, parentCompare); active != 0 {
		t.Fatalf("кадр шага 22: active = %d, ожидается 0 (родитель B)", active)
	}

	// Sift-down обмен: A — ребёнок, B — родитель; после обмена активен A —
	// новое место опущенного родителя.
	parentSwap := frames[22]
	if phase := heapPhaseOf(t, parentSwap); phase != render.HeapPhaseSiftDown {
		t.Fatalf("кадр шага 23: phase = %q, ожидается sift-down", phase)
	}
	swapParent := heapData(t, parentSwap)["swap"].(map[string]any)
	if a, b := int(swapParent["a"].(float64)), int(swapParent["b"].(float64)); a != 1 || b != 0 {
		t.Fatalf("кадр шага 23: swap = %v, ожидается A=1, B=0", swapParent)
	}
	if active := heapActiveOf(t, parentSwap); active != 1 {
		t.Fatalf("кадр шага 23: active = %d, ожидается 1 (A обмена sift-down)", active)
	}

	// Извлечения идут в порядке (priority, value) до пустого состояния.
	var extracted []string
	var extractedFrames []frame.Frame
	for _, f := range frames {
		if heapPhaseOf(t, f) != render.HeapPhasePop {
			continue
		}
		priority, value, ok := heapExtractedOf(t, f)
		if !ok {
			t.Fatalf("кадр шага %d: фаза pop без extracted", f.Step)
		}
		extracted = append(extracted, fmt.Sprintf("%d:%d", priority, value))
		extractedFrames = append(extractedFrames, f)
	}
	wantExtracted := []string{"1:4", "3:2", "4:5", "5:1", "8:3"}
	if strings.Join(extracted, ",") != strings.Join(wantExtracted, ",") {
		t.Fatalf("извлечения = %v, ожидается %v", extracted, wantExtracted)
	}

	// Финальный кадр — пустая куча; извлечённый минимум последнего шага
	// остаётся в снимке, чтобы итог был виден.
	last := frames[len(frames)-1]
	if last.Step != extractedFrames[len(extractedFrames)-1].Step {
		t.Fatalf("последний кадр не совпадает с последним извлечением")
	}
	lastData := heapData(t, last)
	if got := lastData["items"].([]any); len(got) != 0 {
		t.Fatalf("финальный кадр: items = %v, ожидается пустой", got)
	}
	if got := lastData["tree"].([]any); len(got) != 0 {
		t.Fatalf("финальный кадр: tree = %v, ожидается пустое", got)
	}
	if priority, value, ok := heapExtractedOf(t, last); !ok || priority != 8 || value != 3 {
		t.Fatalf("финальный кадр: extracted = (%d, %d, %v), ожидается (8, 3, true)", priority, value, ok)
	}
	if !strings.Contains(last.Explanation, "опустела") {
		t.Fatalf("финальный кадр: пояснение = %q, ожидается упоминание пустой кучи", last.Explanation)
	}
}

// TestRunHeapSiftDownRightChild — при выборе правого ребёнка в sift down
// активной становится правая позиция: A — правый ребёнок, B — левый, и
// Less=true. Существующий сценарий продолжает проверять выбор левого
// ребёнка и сравнение выбранного ребёнка с родителем.
func TestRunHeapSiftDownRightChild(t *testing.T) {
	frames := doRunHeapSSE(t, heapParams(map[string]string{"items": "1 1\n8 2\n3 3\n9 4"}))
	assertHeapFrames(t, frames)

	idx := -1
	for i, f := range frames {
		if heapPhaseOf(t, f) != render.HeapPhaseSiftDown {
			continue
		}
		m, ok := heapCompareOf(t, f)
		if !ok {
			continue
		}
		a := heapNum(t, f, m["a"], "compare.a")
		b := heapNum(t, f, m["b"], "compare.b")
		less, ok := m["less"].(bool)
		if !ok {
			t.Fatalf("кадр шага %d: compare.less не булев: %#v", f.Step, m["less"])
		}
		if a == 2 && b == 1 && less {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatalf("нет кадра сравнения детей с выбором правого ребёнка (A=2, B=1, less=true)")
	}
	childCompare := frames[idx]
	if active := heapActiveOf(t, childCompare); active != 2 {
		t.Fatalf("кадр шага %d: active = %d, ожидается 2 (выбранный правый ребёнок A)", childCompare.Step, active)
	}
	for _, substring := range []string{"правый", "меньше левого", "выбираем правого"} {
		if !strings.Contains(childCompare.Explanation, substring) {
			t.Fatalf("кадр шага %d: пояснение = %q, ожидается упоминание %q", childCompare.Step, childCompare.Explanation, substring)
		}
	}

	// Следующее сравнение — выбранный ребёнок с родителем: поведение
	// прежнее, активен родитель B, который будет опущен обменом.
	if idx+1 >= len(frames) {
		t.Fatalf("после кадра выбора правого ребёнка (шаг %d) нет следующего кадра для сравнения с родителем", childCompare.Step)
	}
	parentCompare := frames[idx+1]
	if phase := heapPhaseOf(t, parentCompare); phase != render.HeapPhaseSiftDown {
		t.Fatalf("кадр шага %d: phase = %q, ожидается sift-down", parentCompare.Step, phase)
	}
	compareParent, ok := heapCompareOf(t, parentCompare)
	if !ok {
		t.Fatalf("кадр шага %d: compare отсутствует, ожидается сравнение с родителем", parentCompare.Step)
	}
	if a, b := heapNum(t, parentCompare, compareParent["a"], "compare.a"), heapNum(t, parentCompare, compareParent["b"], "compare.b"); a != 2 || b != 0 {
		t.Fatalf("кадр шага %d: compare родителя A=%d, B=%d, ожидается A=2, B=0", parentCompare.Step, a, b)
	}
	if active := heapActiveOf(t, parentCompare); active != 0 {
		t.Fatalf("кадр шага %d: active = %d, ожидается 0 (родитель B)", parentCompare.Step, active)
	}
}

// TestRunHeapEmptyScenario — пустое значение items — валидный пустой
// сценарий: только исходный кадр с пустой кучей, без ошибок до SSE.
func TestRunHeapEmptyScenario(t *testing.T) {
	for _, raw := range []string{"", "   ", "\n\n"} {
		params := url.Values{"items": {raw}}
		frames := doRunHeapSSE(t, params)
		if len(frames) != 1 {
			t.Fatalf("items=%q: кадров = %d, ожидается 1 (исходный)", raw, len(frames))
		}
		assertHeapFrames(t, frames)
		data := heapData(t, frames[0])
		if got := data["items"].([]any); len(got) != 0 {
			t.Fatalf("items=%q: items = %v, ожидается пустой", raw, got)
		}
		if !strings.Contains(frames[0].Explanation, "0 элемент") {
			t.Fatalf("items=%q: пояснение = %q, ожидается «0 элемент»", raw, frames[0].Explanation)
		}
	}
}

// TestRunHeapRangeBoundaries — границы числового диапазона обоих полей
// принимаются, значения за границей отклоняются до SSE.
func TestRunHeapRangeBoundaries(t *testing.T) {
	frames := doRunHeapSSE(t, heapURLValues("-1000000 -1000000\n1000000 1000000"))
	assertHeapFrames(t, frames)
	if len(frames) < 2 {
		t.Fatalf("кадров = %d, ожидается хотя бы исходный и вставка", len(frames))
	}
}

// heapURLValues — параметры Run кучи с заданным items.
func heapURLValues(raw string) url.Values {
	return url.Values{"items": {raw}}
}

// TestRunHeapValidation — плохие, отсутствующие или вне-диапазона
// параметры и лимит элементов отвергаются до SSE (400 с JSON-ошибкой).
func TestRunHeapValidation(t *testing.T) {
	var many strings.Builder
	for i := 0; i < 21; i++ {
		if i > 0 {
			many.WriteByte('\n')
		}
		many.WriteString(strconv.Itoa(i) + " " + strconv.Itoa(i))
	}

	tests := []struct {
		name      string
		overrides map[string]string
		remove    []string
		want      string
	}{
		{"нет items", nil, []string{"items"}, "items обязателен"},
		{"одно число", map[string]string{"items": "1"}, nil, "ровно два числа"},
		{"три числа", map[string]string{"items": "1 2 3"}, nil, "ровно два числа"},
		{"priority мусор", map[string]string{"items": "x 2"}, nil, "не удалось разобрать"},
		{"value мусор", map[string]string{"items": "1 x"}, nil, "не удалось разобрать"},
		{"priority ниже границы", map[string]string{"items": "-1000001 0"}, nil, "priority -1000001 вне диапазона"},
		{"priority выше границы", map[string]string{"items": "1000001 0"}, nil, "priority 1000001 вне диапазона"},
		{"value ниже границы", map[string]string{"items": "0 -1000001"}, nil, "value -1000001 вне диапазона"},
		{"value выше границы", map[string]string{"items": "0 1000001"}, nil, "value 1000001 вне диапазона"},
		{"больше 20 элементов", map[string]string{"items": many.String()}, nil, "не более 20 элементов"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := heapParams(tt.overrides)
			for _, name := range tt.remove {
				params.Del(name)
			}
			assertRejectedBeforeSSE(t, doRunHeap(t, params), tt.want)
		})
	}

	t.Run("повторный параметр items", func(t *testing.T) {
		params := heapParams(nil)
		params.Add("items", "1 2")
		assertRejectedBeforeSSE(t, doRunHeap(t, params), "задан 2 раз")
	})
}

// TestRunHeapFrameCountBound — верхняя граница потока на лимите 20
// элементов: не более 1 + 20·(HeapPush + sift-up + 4·(compare+swap)) +
// 20·(HeapPop + sift-down + 4·(2·compare+swap)) = 481 кадра.
func TestRunHeapFrameCountBound(t *testing.T) {
	var b strings.Builder
	for i := 0; i < maxHeapItems; i++ {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(strconv.Itoa(maxHeapItems-i) + " " + strconv.Itoa(i))
	}
	frames := doRunHeapSSE(t, heapURLValues(b.String()))
	assertHeapFrames(t, frames)
	if bound := 1 + maxHeapItems*10 + maxHeapItems*14; len(frames) > bound {
		t.Fatalf("кадров %d выше верхней границы потока %d", len(frames), bound)
	}
	last := frames[len(frames)-1]
	if got := heapData(t, last)["items"].([]any); len(got) != 0 {
		t.Fatalf("финальный кадр: items = %v, ожидается пустой", got)
	}
}

// TestRunHeapMatchesDirectRenderer — кадры эндпоинта совпадают с кадрами,
// собранными напрямую у рендерера.
func TestRunHeapMatchesDirectRenderer(t *testing.T) {
	items := []structures.Item{
		{Priority: 5, Value: 1},
		{Priority: 3, Value: 2},
		{Priority: 8, Value: 3},
		{Priority: 1, Value: 4},
		{Priority: 4, Value: 5},
	}

	frames := doRunHeapSSE(t, heapParams(nil))
	want := render.HeapFrames(items)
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
