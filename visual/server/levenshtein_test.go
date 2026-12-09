// Тесты шва 2 для маршрута /api/run/levenshtein (см. docs/SPEC.md): вход →
// SSE-поток → последовательность кадров kind="levenshtein". Покрываются
// исходный кадр с неизвестной таблицей, базовые случаи, заполнение известной
// маленькой таблицы, кандидаты и tie-break, обратный проход и итоговый
// edit script, пустые строки, Unicode и лимит 20 rune, верхняя граница
// потока mn+2m+2n+3 и отклонение плохих параметров до SSE.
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

	"github.com/EvgeniiIvanov/algo/visual/frame"
	"github.com/EvgeniiIvanov/algo/visual/render"
)

// levenshteinPhases — закрытое множество фаз кадра.
var levenshteinPhases = map[string]bool{
	render.LevenshteinPhaseBase:      true,
	render.LevenshteinPhaseFill:      true,
	render.LevenshteinPhaseBacktrack: true,
	render.LevenshteinPhaseResult:    true,
}

// doRunLevenshtein — запрос Run Левенштейна с готовыми query-параметрами.
func doRunLevenshtein(t *testing.T, params url.Values) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/api/run/levenshtein?"+params.Encode(), nil)
	resp := httptest.NewRecorder()
	NewMux().ServeHTTP(resp, req)
	return resp
}

// levenshteinParams — параметры известного валидного запроса; переопределения
// через Set (пустая строка — настоящее пустое значение параметра).
func levenshteinParams(overrides map[string]string) url.Values {
	params := url.Values{"source": {"cat"}, "target": {"cut"}}
	for k, v := range overrides {
		params.Set(k, v)
	}
	return params
}

// doRunLevenshteinSSE — успешный Run: базовые проверки SSE-ответа + кадры.
func doRunLevenshteinSSE(t *testing.T, params url.Values) []frame.Frame {
	t.Helper()

	resp := doRunLevenshtein(t, params)
	assertSSE(t, resp)
	return readSSEFrames(t, resp)
}

// levenshteinData — снимок Левенштейна кадра после JSON-круговетки (map).
func levenshteinData(t *testing.T, f frame.Frame) map[string]any {
	t.Helper()

	data, ok := f.Data.(map[string]any)
	if !ok {
		t.Fatalf("кадр шага %d: data не является снимком: %#v", f.Step, f.Data)
	}
	return data
}

// levenshteinNum — целое число снимка (JSON-число приходит как float64).
func levenshteinNum(t *testing.T, f frame.Frame, value any, field string) int {
	t.Helper()

	n, ok := value.(float64)
	if !ok || n != float64(int(n)) {
		t.Fatalf("кадр шага %d: поле %s не целое число: %#v", f.Step, field, value)
	}
	return int(n)
}

// levenshteinStrings — массив строк снимка.
func levenshteinStrings(t *testing.T, f frame.Frame, value any, field string) []string {
	t.Helper()

	raw, ok := value.([]any)
	if !ok {
		t.Fatalf("кадр шага %d: поле %s не массив: %#v", f.Step, field, value)
	}
	out := make([]string, len(raw))
	for i, item := range raw {
		s, ok := item.(string)
		if !ok {
			t.Fatalf("кадр шага %d: %s[%d] не строка: %#v", f.Step, field, i, item)
		}
		out[i] = s
	}
	return out
}

// levenshteinTable — таблица кадра: значения ячеек и признак вычисленности.
func levenshteinTable(t *testing.T, f frame.Frame) ([][]int, [][]bool) {
	t.Helper()

	raw, ok := levenshteinData(t, f)["table"].([]any)
	if !ok {
		t.Fatalf("кадр шага %d: table не массив", f.Step)
	}
	values := make([][]int, len(raw))
	known := make([][]bool, len(raw))
	for i, rowRaw := range raw {
		row, ok := rowRaw.([]any)
		if !ok {
			t.Fatalf("кадр шага %d: table[%d] не массив", f.Step, i)
		}
		values[i] = make([]int, len(row))
		known[i] = make([]bool, len(row))
		for j, cellRaw := range row {
			cell, ok := cellRaw.(map[string]any)
			if !ok {
				t.Fatalf("кадр шага %d: table[%d][%d] не объект", f.Step, i, j)
			}
			values[i][j] = levenshteinNum(t, f, cell["value"], fmt.Sprintf("table[%d][%d].value", i, j))
			known[i][j], ok = cell["known"].(bool)
			if !ok {
				t.Fatalf("кадр шага %d: table[%d][%d].known не булев", f.Step, i, j)
			}
		}
	}
	return values, known
}

// levenshteinActive — активная ячейка шага: i, j, наличие.
func levenshteinActive(t *testing.T, f frame.Frame) (i, j int, ok bool) {
	t.Helper()

	raw := levenshteinData(t, f)["active"]
	if raw == nil {
		return 0, 0, false
	}
	m, ok := raw.(map[string]any)
	if !ok {
		t.Fatalf("кадр шага %d: active не объект: %#v", f.Step, raw)
	}
	return levenshteinNum(t, f, m["i"], "active.i"), levenshteinNum(t, f, m["j"], "active.j"), true
}

// levenshteinCandidatesOf — кандидаты шага: delete, insert, diag, diagOp,
// наличие.
func levenshteinCandidatesOf(t *testing.T, f frame.Frame) (del, ins, diag int, diagOp string, ok bool) {
	t.Helper()

	raw := levenshteinData(t, f)["candidates"]
	if raw == nil {
		return 0, 0, 0, "", false
	}
	m, ok := raw.(map[string]any)
	if !ok {
		t.Fatalf("кадр шага %d: candidates не объект: %#v", f.Step, raw)
	}
	del = levenshteinNum(t, f, m["delete"], "candidates.delete")
	ins = levenshteinNum(t, f, m["insert"], "candidates.insert")
	diag = levenshteinNum(t, f, m["diag"], "candidates.diag")
	diagOp, ok = m["diagOp"].(string)
	if !ok {
		t.Fatalf("кадр шага %d: candidates.diagOp не строка", f.Step)
	}
	return del, ins, diag, diagOp, true
}

// levenshteinPath — переходы обратного прохода кадра.
func levenshteinPath(t *testing.T, f frame.Frame) []map[string]any {
	t.Helper()

	raw, ok := levenshteinData(t, f)["path"].([]any)
	if !ok {
		t.Fatalf("кадр шага %d: path не массив", f.Step)
	}
	out := make([]map[string]any, len(raw))
	for i, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: path[%d] не объект", f.Step, i)
		}
		out[i] = m
	}
	return out
}

// levenshteinScript — итоговый edit script кадра как тройки «op a b».
func levenshteinScript(t *testing.T, f frame.Frame) [][3]string {
	t.Helper()

	raw, ok := levenshteinData(t, f)["script"].([]any)
	if !ok {
		t.Fatalf("кадр шага %d: script не массив", f.Step)
	}
	out := make([][3]string, len(raw))
	for i, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("кадр шага %d: script[%d] не объект", f.Step, i)
		}
		op, _ := m["op"].(string)
		a, _ := m["a"].(string)
		b, _ := m["b"].(string)
		out[i] = [3]string{op, a, b}
	}
	return out
}

// knownCount — число известных ячеек таблицы.
func knownCount(known [][]bool) int {
	count := 0
	for _, row := range known {
		for _, k := range row {
			if k {
				count++
			}
		}
	}
	return count
}

// assertLevenshteinFrames — общий прогон последовательности кадров: шаги с 1
// по порядку и контрактные проверки каждого кадра.
func assertLevenshteinFrames(t *testing.T, frames []frame.Frame, sourceLen, targetLen int) {
	t.Helper()

	for i, f := range frames {
		if f.Step != i+1 {
			t.Fatalf("кадр %d: step = %d, ожидается %d", i, f.Step, i+1)
		}
		if f.Kind != frame.KindLevenshtein {
			t.Fatalf("кадр шага %d: kind = %q, ожидается %q", f.Step, f.Kind, frame.KindLevenshtein)
		}
		if f.Explanation == "" {
			t.Fatalf("кадр шага %d: пустое пояснение", f.Step)
		}

		data := levenshteinData(t, f)
		for _, key := range []string{"source", "target", "table", "phase", "active",
			"candidates", "chosen", "path", "distance", "script"} {
			if _, has := data[key]; !has {
				t.Fatalf("кадр шага %d: в снимке нет поля %q", f.Step, key)
			}
		}

		if got := levenshteinStrings(t, f, data["source"], "source"); len(got) != sourceLen {
			t.Fatalf("кадр шага %d: source = %v, ожидается %d rune", f.Step, got, sourceLen)
		}
		if got := levenshteinStrings(t, f, data["target"], "target"); len(got) != targetLen {
			t.Fatalf("кадр шага %d: target = %v, ожидается %d rune", f.Step, got, targetLen)
		}

		values, _ := levenshteinTable(t, f)
		if len(values) != sourceLen+1 {
			t.Fatalf("кадр шага %d: table строк %d, ожидается %d", f.Step, len(values), sourceLen+1)
		}
		for i, row := range values {
			if len(row) != targetLen+1 {
				t.Fatalf("кадр шага %d: table[%d] длины %d, ожидается %d", f.Step, i, len(row), targetLen+1)
			}
			for j, v := range row {
				if v < 0 {
					t.Fatalf("кадр шага %d: table[%d][%d] = %d < 0", f.Step, i, j, v)
				}
			}
		}

		phase, ok := data["phase"].(string)
		if !ok || !levenshteinPhases[phase] {
			t.Fatalf("кадр шага %d: phase = %#v, ожидается base/fill/backtrack/result", f.Step, data["phase"])
		}
		if i, j, ok := levenshteinActive(t, f); ok && (i < 0 || i > sourceLen || j < 0 || j > targetLen) {
			t.Fatalf("кадр шага %d: active (%d,%d) вне таблицы", f.Step, i, j)
		}
		if _, _, _, _, ok := levenshteinCandidatesOf(t, f); !ok && data["candidates"] != nil {
			t.Fatalf("кадр шага %d: candidates не null и не объект", f.Step)
		}
		chosen, ok := data["chosen"].(string)
		if !ok {
			t.Fatalf("кадр шага %d: chosen не строка", f.Step)
		}
		if chosen != "" && !levenshteinOp(chosen) {
			t.Fatalf("кадр шага %d: chosen = %q", f.Step, chosen)
		}
		for k, step := range levenshteinPath(t, f) {
			i := levenshteinNum(t, f, step["i"], fmt.Sprintf("path[%d].i", k))
			j := levenshteinNum(t, f, step["j"], fmt.Sprintf("path[%d].j", k))
			nextI := levenshteinNum(t, f, step["nextI"], fmt.Sprintf("path[%d].nextI", k))
			nextJ := levenshteinNum(t, f, step["nextJ"], fmt.Sprintf("path[%d].nextJ", k))
			if i < 0 || i > sourceLen || j < 0 || j > targetLen ||
				nextI < 0 || nextI > sourceLen || nextJ < 0 || nextJ > targetLen {
				t.Fatalf("кадр шага %d: переход path[%d] вне таблицы", f.Step, k)
			}
			if op, _ := step["op"].(string); !levenshteinOp(op) {
				t.Fatalf("кадр шага %d: path[%d].op = %q", f.Step, k, op)
			}
		}
		if distance := levenshteinNum(t, f, data["distance"], "distance"); distance < -1 {
			t.Fatalf("кадр шага %d: distance = %d < -1", f.Step, distance)
		}
		levenshteinScript(t, f)
	}
}

// levenshteinOp — известная операция снимка.
func levenshteinOp(op string) bool {
	switch op {
	case "match", "replace", "insert", "delete":
		return true
	}
	return false
}

// TestRunLevenshteinCatToCut — известная маленькая таблица «cat» → «cut»:
// старт с неизвестной таблицей, семь базовых ячеек, девять внутренних,
// обратный проход из (3,3) в (0,0), расстояние 1 и script с заменой a→u.
func TestRunLevenshteinCatToCut(t *testing.T) {
	frames := doRunLevenshteinSSE(t, levenshteinParams(nil))
	assertLevenshteinFrames(t, frames, 3, 3)

	// 1 старт + 7 базовых + 9 внутренних + 3 backtrack + 1 итог.
	if len(frames) != 21 {
		t.Fatalf("кадров = %d, ожидается 21", len(frames))
	}

	start := frames[0]
	startData := levenshteinData(t, start)
	if startData["phase"] != render.LevenshteinPhaseBase {
		t.Fatalf("исходный кадр: phase = %v, ожидается base", startData["phase"])
	}
	if _, _, ok := levenshteinActive(t, start); ok {
		t.Fatalf("исходный кадр: активной ячейки быть не должно")
	}
	if _, _, _, _, ok := levenshteinCandidatesOf(t, start); ok {
		t.Fatalf("исходный кадр: кандидатов быть не должно")
	}
	_, known := levenshteinTable(t, start)
	if got := knownCount(known); got != 0 {
		t.Fatalf("исходный кадр: известных ячеек %d, ожидается 0", got)
	}
	if distance := levenshteinNum(t, start, startData["distance"], "distance"); distance != -1 {
		t.Fatalf("исходный кадр: distance = %d, ожидается -1", distance)
	}
	if path := levenshteinPath(t, start); len(path) != 0 {
		t.Fatalf("исходный кадр: path = %v, ожидается пустой", path)
	}
	if script := levenshteinScript(t, start); len(script) != 0 {
		t.Fatalf("исходный кадр: script = %v, ожидается пустой", script)
	}

	// Базовые ячейки: ровно по одному новому известному значению на кадр.
	base := 0
	for _, f := range frames {
		if levenshteinData(t, f)["phase"] != render.LevenshteinPhaseBase {
			continue
		}
		if _, _, ok := levenshteinActive(t, f); !ok {
			continue // исходный кадр
		}
		base++
		i, j, _ := levenshteinActive(t, f)
		values, known := levenshteinTable(t, f)
		if knownCount(known) != base {
			t.Fatalf("базовый кадр %d: известных ячеек %d", base, knownCount(known))
		}
		if !known[i][j] {
			t.Fatalf("базовый кадр %d: активная ячейка (%d,%d) не помечена вычисленной", base, i, j)
		}
		want := 0
		if i > 0 && j == 0 {
			want = i
		} else if i == 0 {
			want = j
		}
		if values[i][j] != want {
			t.Fatalf("базовый кадр %d: D[%d][%d] = %d, ожидается %d", base, i, j, values[i][j], want)
		}
	}
	if base != 7 {
		t.Fatalf("базовых кадров = %d, ожидается 7", base)
	}

	// Внутренние ячейки: 9 кадров с тремя кандидатами и выбранной операцией.
	fill := 0
	for _, f := range frames {
		if levenshteinData(t, f)["phase"] != render.LevenshteinPhaseFill {
			continue
		}
		fill++
		if _, _, _, _, ok := levenshteinCandidatesOf(t, f); !ok {
			t.Fatalf("fill-кадр %d: нет кандидатов", fill)
		}
		if chosen, _ := levenshteinData(t, f)["chosen"].(string); !levenshteinOp(chosen) {
			t.Fatalf("fill-кадр %d: chosen = %q", fill, chosen)
		}
	}
	if fill != 9 {
		t.Fatalf("fill-кадров = %d, ожидается 9", fill)
	}

	// Первая внутренняя ячейка D[1][1] = 0 (c = c): кандидаты 2, 2, 0.
	framesByActive := map[[2]int]frame.Frame{}
	for _, f := range frames {
		if levenshteinData(t, f)["phase"] != render.LevenshteinPhaseFill {
			continue
		}
		if i, j, ok := levenshteinActive(t, f); ok {
			framesByActive[[2]int{i, j}] = f
		}
	}
	first := framesByActive[[2]int{1, 1}]
	if first.Step == 0 {
		t.Fatalf("не найден fill-кадр для D[1][1]")
	}
	del, ins, diag, diagOp, ok := levenshteinCandidatesOf(t, first)
	if !ok || del != 2 || ins != 2 || diag != 0 || diagOp != "match" {
		t.Fatalf("D[1][1]: кандидаты = (%d, %d, %d, %s), ожидается (2, 2, 0, match)", del, ins, diag, diagOp)
	}
	if chosen, _ := levenshteinData(t, first)["chosen"].(string); chosen != "match" {
		t.Fatalf("D[1][1]: chosen = %q, ожидается match", chosen)
	}

	// Обратный проход: путь растёт от (3,3) к (0,0).
	backtrack := []frame.Frame{}
	for _, f := range frames {
		if levenshteinData(t, f)["phase"] == render.LevenshteinPhaseBacktrack {
			backtrack = append(backtrack, f)
		}
	}
	if len(backtrack) != 3 {
		t.Fatalf("backtrack-кадров = %d, ожидается 3", len(backtrack))
	}
	for k, f := range backtrack {
		path := levenshteinPath(t, f)
		if len(path) != k+1 {
			t.Fatalf("backtrack-кадр %d: длина path = %d, ожидается %d", k+1, len(path), k+1)
		}
	}
	lastStep := levenshteinPath(t, backtrack[len(backtrack)-1])[2]
	if nextI := levenshteinNum(t, backtrack[len(backtrack)-1], lastStep["nextI"], "path.nextI"); nextI != 0 {
		t.Fatalf("последний переход: nextI = %d, ожидается 0", nextI)
	}
	if nextJ := levenshteinNum(t, backtrack[len(backtrack)-1], lastStep["nextJ"], "path.nextJ"); nextJ != 0 {
		t.Fatalf("последний переход: nextJ = %d, ожидается 0", nextJ)
	}

	// Итоговый кадр: полная таблица, расстояние 1 и script match/replace/match.
	last := frames[len(frames)-1]
	lastData := levenshteinData(t, last)
	if lastData["phase"] != render.LevenshteinPhaseResult {
		t.Fatalf("итоговый кадр: phase = %v, ожидается result", lastData["phase"])
	}
	if distance := levenshteinNum(t, last, lastData["distance"], "distance"); distance != 1 {
		t.Fatalf("итоговый кадр: distance = %d, ожидается 1", distance)
	}
	values, known := levenshteinTable(t, last)
	wantTable := [][]int{
		{0, 1, 2, 3},
		{1, 0, 1, 2},
		{2, 1, 1, 2},
		{3, 2, 2, 1},
	}
	if !equalInts(values[0], wantTable[0]) || !equalInts(values[1], wantTable[1]) ||
		!equalInts(values[2], wantTable[2]) || !equalInts(values[3], wantTable[3]) {
		t.Fatalf("итоговая таблица = %v, ожидается %v", values, wantTable)
	}
	if got := knownCount(known); got != 16 {
		t.Fatalf("итоговая таблица: известных ячеек %d, ожидается 16", got)
	}
	wantScript := [][3]string{
		{"match", "c", "c"},
		{"replace", "a", "u"},
		{"match", "t", "t"},
	}
	if got := levenshteinScript(t, last); !equalScript(got, wantScript) {
		t.Fatalf("script = %v, ожидается %v", got, wantScript)
	}
	if _, _, ok := levenshteinActive(t, last); ok {
		t.Fatalf("итоговый кадр: активной ячейки быть не должно")
	}
	if !strings.Contains(last.Explanation, "расстояние 1") {
		t.Fatalf("итоговый кадр: пояснение = %q", last.Explanation)
	}
}

// equalScript — равенство edit script.
func equalScript(got, want [][3]string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// TestRunLevenshteinTieBreak — при равных кандидатах выбирается диагональ:
// «ab» → «ba» даёт две замены, а не удаление со вставкой.
func TestRunLevenshteinTieBreak(t *testing.T) {
	frames := doRunLevenshteinSSE(t, levenshteinParams(map[string]string{
		"source": "ab",
		"target": "ba",
	}))
	assertLevenshteinFrames(t, frames, 2, 2)

	var corner frame.Frame
	for _, f := range frames {
		if levenshteinData(t, f)["phase"] != render.LevenshteinPhaseFill {
			continue
		}
		if i, j, ok := levenshteinActive(t, f); ok && i == 2 && j == 2 {
			corner = f
		}
	}
	if corner.Step == 0 {
		t.Fatalf("не найден fill-кадр для D[2][2]")
	}
	del, ins, diag, diagOp, ok := levenshteinCandidatesOf(t, corner)
	if !ok || del != 2 || ins != 2 || diag != 2 || diagOp != "replace" {
		t.Fatalf("D[2][2]: кандидаты = (%d, %d, %d, %s), ожидается (2, 2, 2, replace)", del, ins, diag, diagOp)
	}
	if chosen, _ := levenshteinData(t, corner)["chosen"].(string); chosen != "replace" {
		t.Fatalf("D[2][2]: chosen = %q, ожидается replace (диагональ важнее delete/insert)", chosen)
	}

	last := frames[len(frames)-1]
	wantScript := [][3]string{
		{"replace", "a", "b"},
		{"replace", "b", "a"},
	}
	if got := levenshteinScript(t, last); !equalScript(got, wantScript) {
		t.Fatalf("script = %v, ожидается %v", got, wantScript)
	}
	if distance := levenshteinNum(t, last, levenshteinData(t, last)["distance"], "distance"); distance != 2 {
		t.Fatalf("distance = %d, ожидается 2", distance)
	}
}

// TestRunLevenshteinEmptyStrings — пустые source/target валидны: пустая
// таблица 1×1, расстояние 0 и пустой script.
func TestRunLevenshteinEmptyStrings(t *testing.T) {
	frames := doRunLevenshteinSSE(t, levenshteinParams(map[string]string{
		"source": "",
		"target": "",
	}))
	assertLevenshteinFrames(t, frames, 0, 0)
	if len(frames) != 3 {
		t.Fatalf("кадров = %d, ожидается 3 (старт, D[0][0], итог)", len(frames))
	}
	last := frames[len(frames)-1]
	if distance := levenshteinNum(t, last, levenshteinData(t, last)["distance"], "distance"); distance != 0 {
		t.Fatalf("distance = %d, ожидается 0", distance)
	}
	if script := levenshteinScript(t, last); len(script) != 0 {
		t.Fatalf("script = %v, ожидается пустой", script)
	}
}

// TestRunLevenshteinOneEmptyString — пустая target: только удаления;
// пустая source: только вставки; граница потока выполняется.
func TestRunLevenshteinOneEmptyString(t *testing.T) {
	frames := doRunLevenshteinSSE(t, levenshteinParams(map[string]string{
		"source": "abc",
		"target": "",
	}))
	assertLevenshteinFrames(t, frames, 3, 0)
	last := frames[len(frames)-1]
	wantScript := [][3]string{
		{"delete", "a", ""},
		{"delete", "b", ""},
		{"delete", "c", ""},
	}
	if got := levenshteinScript(t, last); !equalScript(got, wantScript) {
		t.Fatalf("script = %v, ожидается %v", got, wantScript)
	}
	if distance := levenshteinNum(t, last, levenshteinData(t, last)["distance"], "distance"); distance != 3 {
		t.Fatalf("distance = %d, ожидается 3", distance)
	}

	frames = doRunLevenshteinSSE(t, levenshteinParams(map[string]string{
		"source": "",
		"target": "ab",
	}))
	assertLevenshteinFrames(t, frames, 0, 2)
	last = frames[len(frames)-1]
	wantScript = [][3]string{
		{"insert", "", "a"},
		{"insert", "", "b"},
	}
	if got := levenshteinScript(t, last); !equalScript(got, wantScript) {
		t.Fatalf("script = %v, ожидается %v", got, wantScript)
	}
}

// TestRunLevenshteinNULRuneExplanation — NUL (U+0000) — допустимый Unicode
// scalar, но невидим в тексте. И в backtracking-, и в итоговом кадре он не
// должен молча исчезать: для match/replace/delete/insert rune печатается
// как U+0000 (NUL), а сырой NUL в пояснение не попадает. Снимок при этом
// сохраняет сырые rune.
func TestRunLevenshteinNULRuneExplanation(t *testing.T) {
	tests := []struct {
		name   string
		source string
		target string
	}{
		{"replace", "\x00", "a"},
		{"delete", "\x00", ""},
		{"insert", "", "\x00"},
		{"match", "\x00", "\x00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			frames := doRunLevenshteinSSE(t, levenshteinParams(map[string]string{
				"source": tt.source,
				"target": tt.target,
			}))
			assertLevenshteinFrames(t, frames, len([]rune(tt.source)), len([]rune(tt.target)))

			assertVisibleNUL := func(f frame.Frame) {
				t.Helper()
				if strings.ContainsRune(f.Explanation, 0) {
					t.Fatalf("кадр шага %d: в пояснении сырой NUL: %q", f.Step, f.Explanation)
				}
				if !strings.Contains(f.Explanation, "U+0000 (NUL)") {
					t.Fatalf("кадр шага %d: NUL пропал из пояснения: %q", f.Step, f.Explanation)
				}
			}

			backtrack := 0
			results := 0
			for _, f := range frames {
				switch levenshteinData(t, f)["phase"] {
				case render.LevenshteinPhaseBacktrack:
					backtrack++
					assertVisibleNUL(f)
				case render.LevenshteinPhaseResult:
					results++
					assertVisibleNUL(f)
				}
			}
			if backtrack == 0 {
				t.Fatalf("нет backtrack-кадров")
			}
			if results != 1 {
				t.Fatalf("итоговых кадров = %d, ожидается 1", results)
			}
		})
	}
}

// TestRunLevenshteinUnicode — сравнение по Unicode rune: supplementary rune
// занимает одну ячейку, лимит 20 считается по rune, а не по байтам.
func TestRunLevenshteinUnicode(t *testing.T) {
	frames := doRunLevenshteinSSE(t, levenshteinParams(map[string]string{
		"source": "😀a",
		"target": "😀",
	}))
	assertLevenshteinFrames(t, frames, 2, 1)
	last := frames[len(frames)-1]
	if got := levenshteinStrings(t, last, levenshteinData(t, last)["source"], "source"); len(got) != 2 || got[0] != "😀" {
		t.Fatalf("source = %v, ожидается [😀 a]", got)
	}
	if distance := levenshteinNum(t, last, levenshteinData(t, last)["distance"], "distance"); distance != 1 {
		t.Fatalf("distance = %d, ожидается 1", distance)
	}
	if script := levenshteinScript(t, last); len(script) == 0 {
		t.Fatalf("script пуст, ожидается удаление a")
	}

	// 20 supplementary rune — 80 байт, но 20 rune: граница принимается.
	twenty := strings.Repeat("😀", 20)
	frames = doRunLevenshteinSSE(t, levenshteinParams(map[string]string{
		"source": twenty,
		"target": "",
	}))
	assertLevenshteinFrames(t, frames, 20, 0)
	last = frames[len(frames)-1]
	if distance := levenshteinNum(t, last, levenshteinData(t, last)["distance"], "distance"); distance != 20 {
		t.Fatalf("distance = %d, ожидается 20", distance)
	}
}

// TestRunLevenshteinFrameCountBound — верхняя граница потока mn+2m+2n+3;
// на границе 20/20 rune это 483 кадра.
func TestRunLevenshteinFrameCountBound(t *testing.T) {
	source := strings.Repeat("a", 20)
	target := strings.Repeat("b", 20)
	frames := doRunLevenshteinSSE(t, levenshteinParams(map[string]string{
		"source": source,
		"target": target,
	}))
	assertLevenshteinFrames(t, frames, 20, 20)

	bound := 20*20 + 2*20 + 2*20 + 3
	if bound != 483 {
		t.Fatalf("граница = %d, ожидается 483", bound)
	}
	if len(frames) > bound {
		t.Fatalf("кадров %d выше верхней границы потока %d", len(frames), bound)
	}
}

// TestRunLevenshteinMatchesDirectRenderer — кадры эндпоинта совпадают с
// кадрами, собранными напрямую у рендерера.
func TestRunLevenshteinMatchesDirectRenderer(t *testing.T) {
	frames := doRunLevenshteinSSE(t, levenshteinParams(nil))
	want, err := render.LevenshteinFrames("cat", "cut")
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

// TestRunLevenshteinValidation — отсутствующие, повторные, невалидные
// (UTF-8/surrogate) и превышающие лимит параметры отвергаются до SSE.
func TestRunLevenshteinValidation(t *testing.T) {
	tests := []struct {
		name      string
		overrides map[string]string
		remove    []string
		want      string
	}{
		{"нет source", nil, []string{"source"}, "параметр source обязателен"},
		{"нет target", nil, []string{"target"}, "параметр target обязателен"},
		{"source 21 rune", map[string]string{"source": strings.Repeat("a", 21)}, nil, "не более 20 rune"},
		{"target 21 rune", map[string]string{"target": strings.Repeat("b", 21)}, nil, "не более 20 rune"},
		{"source невалидный UTF-8", map[string]string{"source": "\xff"}, nil, "валидным UTF-8"},
		{"target невалидный UTF-8", map[string]string{"target": "\xff"}, nil, "валидным UTF-8"},
		{"source одиночная surrogate", map[string]string{"source": "\xed\xa0\x80"}, nil, "UTF-8"},
		{"target одиночная surrogate", map[string]string{"target": "\xed\xa0\x80"}, nil, "UTF-8"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := levenshteinParams(tt.overrides)
			for _, name := range tt.remove {
				params.Del(name)
			}
			assertRejectedBeforeSSE(t, doRunLevenshtein(t, params), tt.want)
		})
	}

	t.Run("повторный параметр source", func(t *testing.T) {
		params := levenshteinParams(nil)
		params.Add("source", "dog")
		assertRejectedBeforeSSE(t, doRunLevenshtein(t, params), "задан 2 раз")
	})

	t.Run("повторный параметр target", func(t *testing.T) {
		params := levenshteinParams(nil)
		params.Add("target", "dog")
		assertRejectedBeforeSSE(t, doRunLevenshtein(t, params), "задан 2 раз")
	})

	t.Run("ровно 20 rune принимается", func(t *testing.T) {
		params := levenshteinParams(map[string]string{
			"source": strings.Repeat("a", 20),
			"target": strings.Repeat("b", 20),
		})
		resp := doRunLevenshtein(t, params)
		assertSSE(t, resp)
	})
}
