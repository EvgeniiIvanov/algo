// Frame Renderer расстояния Левенштейна: типизированные события
// algorithms/dp → самодостаточные кадры kind="levenshtein"
// (ADR-0001 + ADR-0002). Каждый кадр несёт полный снимок: source/target как
// последовательности rune, DP-таблицу с признаком вычисленности, активную
// ячейку, кандидатов и выбранную операцию шага, фазу
// base/fill/backtrack/result, накопленный путь обратного прохода и (на
// итоговом кадре) расстояние с edit script.
//
// Рендерер не повторяет алгоритм: значения ячеек и выбранные операции
// приходят в InitEvent/CellEvent, путь — в BacktrackEvent, итог — в
// ResultEvent. Собственное начальное состояние строит исходный кадр с
// полностью неизвестной таблицей до первого события.
package render

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/EvgeniiIvanov/algo/algorithms/dp"
	"github.com/EvgeniiIvanov/algo/visual/frame"
)

// Фазы кадра kind="levenshtein" — закрытое множество.
const (
	LevenshteinPhaseBase      = "base"
	LevenshteinPhaseFill      = "fill"
	LevenshteinPhaseBacktrack = "backtrack"
	LevenshteinPhaseResult    = "result"
)

// LevenshteinCell — ячейка DP-таблицы: значение и признак вычисленности.
// Невычисленная ячейка хранит нулевое значение, но Known=false.
type LevenshteinCell struct {
	Value int  `json:"value"`
	Known bool `json:"known"`
}

// LevenshteinCellRef — координаты ячейки таблицы: i — префикс source,
// j — префикс target.
type LevenshteinCellRef struct {
	I int `json:"i"`
	J int `json:"j"`
}

// LevenshteinCandidates — три кандидата внутренней ячейки: стоимости
// удаления, вставки и диагонали, а также операция диагонали
// (match или replace).
type LevenshteinCandidates struct {
	Delete int    `json:"delete"`
	Insert int    `json:"insert"`
	Diag   int    `json:"diag"`
	DiagOp string `json:"diagOp"`
}

// LevenshteinPathStep — один переход обратного прохода: из (I,J) в
// (NextI,NextJ) выбранной операцией Op; A/B — rune исходной/целевой строки
// (пустая строка, если операция её не использует).
type LevenshteinPathStep struct {
	I     int    `json:"i"`
	J     int    `json:"j"`
	Op    string `json:"op"`
	A     string `json:"a"`
	B     string `json:"b"`
	NextI int    `json:"nextI"`
	NextJ int    `json:"nextJ"`
}

// LevenshteinScriptStep — операция итогового edit script в прямом порядке
// преобразования; A/B — задействованные rune (пустая строка — нет).
type LevenshteinScriptStep struct {
	Op string `json:"op"`
	A  string `json:"a"`
	B  string `json:"b"`
}

// LevenshteinSnapshot — снимок Run Левенштейна в кадре kind="levenshtein".
// Самодостаточен (ADR-0002): source/target и полная таблица копируются в
// каждый кадр, клиент ничего не накапливает.
type LevenshteinSnapshot struct {
	Source     []string                `json:"source"`     // rune исходной строки; не nil
	Target     []string                `json:"target"`     // rune целевой строки; не nil
	Table      [][]LevenshteinCell     `json:"table"`      // (len(source)+1) × (len(target)+1); не nil
	Phase      string                  `json:"phase"`      // base/fill/backtrack/result
	Active     *LevenshteinCellRef     `json:"active"`     // активная ячейка; nil — шаг без ячейки
	Candidates *LevenshteinCandidates  `json:"candidates"` // кандидаты внутренней ячейки; nil — не fill
	Chosen     string                  `json:"chosen"`     // выбранная операция шага; пусто — нет
	Path       []LevenshteinPathStep   `json:"path"`       // переходы обратного прохода; не nil
	Distance   int                     `json:"distance"`   // расстояние; -1 — ещё неизвестно
	Script     []LevenshteinScriptStep `json:"script"`     // итоговый edit script; пусто до result
}

// LevenshteinRun — Frame Renderer Левенштейна: прогоняет алгоритм в режиме
// наблюдения (ADR-0001) и строит исходный кадр, по кадру на каждое событие
// (базовая ячейка, внутренняя ячейка, переход backtracking) и итоговый кадр.
// Ошибка библиотеки (невалидный UTF-8) возвращается до первого кадра.
func LevenshteinRun(source, target string, emit func(frame.Frame)) error {
	// Валидируем вход до исходного кадра: прямой пользователь функции не
	// должен получить кадр и ошибку одновременно. Проверка совпадает с
	// библиотечной (dp.ErrInvalidUTF8), но выполняется раньше эмиссии.
	if !utf8.ValidString(source) || !utf8.ValidString(target) {
		return dp.ErrInvalidUTF8
	}

	src, tgt := []rune(source), []rune(target)

	r := &levenshteinFrames{
		source:   runeStrings(src),
		target:   runeStrings(tgt),
		table:    make([][]LevenshteinCell, len(src)+1),
		phase:    LevenshteinPhaseBase,
		distance: -1,
		path:     []LevenshteinPathStep{},
		script:   []LevenshteinScriptStep{},
		emit:     emit,
	}
	for i := range r.table {
		r.table[i] = make([]LevenshteinCell, len(tgt)+1)
	}

	r.startFrame()

	_, err := dp.LevenshteinWithEmitter(source, target, levenshteinEmitter{r})
	if err != nil {
		return err
	}
	return nil
}

// LevenshteinFrames — все кадры Левенштейна сразу (удобно для тестов и для
// маршрута, который отклоняет ошибку до начала SSE).
func LevenshteinFrames(source, target string) ([]frame.Frame, error) {
	var frames []frame.Frame
	if err := LevenshteinRun(source, target, func(f frame.Frame) {
		frames = append(frames, f)
	}); err != nil {
		return nil, err
	}
	return frames, nil
}

// levenshteinFrames — накапливает состояние между событиями и строит кадры.
type levenshteinFrames struct {
	source     []string
	target     []string
	table      [][]LevenshteinCell
	phase      string
	active     *LevenshteinCellRef
	candidates *LevenshteinCandidates
	chosen     string
	path       []LevenshteinPathStep
	distance   int
	script     []LevenshteinScriptStep
	step       int
	emit       func(frame.Frame)
}

// levenshteinEmitter — адаптер algorithms.Emitter[dp.LevenshteinEvent] к
// сборщику кадров: одно событие → изменение состояния и один кадр.
type levenshteinEmitter struct{ r *levenshteinFrames }

func (e levenshteinEmitter) Emit(ev dp.LevenshteinEvent) {
	switch event := ev.(type) {
	case dp.InitEvent:
		e.r.init(event)
	case dp.CellEvent:
		e.r.cell(event)
	case dp.BacktrackEvent:
		e.r.backtrack(event)
	case dp.ResultEvent:
		e.r.result(event)
	}
}

// init — присвоение базовой ячейки: кадр фазы base с активной ячейкой.
func (r *levenshteinFrames) init(ev dp.InitEvent) {
	r.phase = LevenshteinPhaseBase
	r.table[ev.I][ev.J] = LevenshteinCell{Value: ev.Value, Known: true}
	r.active = &LevenshteinCellRef{I: ev.I, J: ev.J}
	r.candidates = nil
	r.chosen = ev.Op.String()
	r.frame(levenshteinInitExplanation(ev))
}

// cell — вычисление внутренней ячейки: кадр фазы fill с тремя кандидатами
// и выбранной операцией.
func (r *levenshteinFrames) cell(ev dp.CellEvent) {
	r.phase = LevenshteinPhaseFill
	r.table[ev.I][ev.J] = LevenshteinCell{Value: ev.Value, Known: true}
	r.active = &LevenshteinCellRef{I: ev.I, J: ev.J}
	r.candidates = &LevenshteinCandidates{
		Delete: ev.CandDelete,
		Insert: ev.CandInsert,
		Diag:   ev.CandDiag,
		DiagOp: ev.DiagOp.String(),
	}
	r.chosen = ev.Chosen.String()
	r.frame(fmt.Sprintf(
		"Вычисляем D[%d][%d]: удаление D[%d][%d]+1 = %d, вставка D[%d][%d]+1 = %d, диагональ D[%d][%d]+cost = %d (%s). Минимум %d — выбираем %s; при равенстве приоритет у диагонали, затем удаления, затем вставки.",
		ev.I, ev.J, ev.I-1, ev.J, ev.CandDelete, ev.I, ev.J-1, ev.CandInsert,
		ev.I-1, ev.J-1, ev.CandDiag, levenshteinOpLabel(ev.DiagOp),
		ev.Value, levenshteinOpLabel(ev.Chosen),
	))
}

// backtrack — переход обратного прохода: кадр фазы backtrack, активная
// ячейка — начало перехода, путь накапливается в порядке (m,n) → (0,0).
func (r *levenshteinFrames) backtrack(ev dp.BacktrackEvent) {
	r.phase = LevenshteinPhaseBacktrack
	r.active = &LevenshteinCellRef{I: ev.I, J: ev.J}
	r.candidates = nil
	r.chosen = ev.Op.String()
	a, b := levenshteinStepRunes(ev.Op, ev.A, ev.B)
	r.path = append(r.path, LevenshteinPathStep{
		I:     ev.I,
		J:     ev.J,
		Op:    ev.Op.String(),
		A:     a,
		B:     b,
		NextI: ev.NextI,
		NextJ: ev.NextJ,
	})
	r.frame(fmt.Sprintf(
		"Обратный проход: из D[%d][%d] операция %s%s ведёт в D[%d][%d].",
		ev.I, ev.J, levenshteinOpLabel(ev.Op), levenshteinStepOperands(ev.Op, ev.A, ev.B),
		ev.NextI, ev.NextJ,
	))
}

// result — итоговый кадр: расстояние и edit script в прямом порядке.
func (r *levenshteinFrames) result(ev dp.ResultEvent) {
	r.phase = LevenshteinPhaseResult
	r.active = nil
	r.candidates = nil
	r.chosen = ""
	r.distance = ev.Distance
	r.script = make([]LevenshteinScriptStep, len(ev.Steps))
	for i, step := range ev.Steps {
		a, b := levenshteinStepRunes(step.Op, step.A, step.B)
		r.script[i] = LevenshteinScriptStep{
			Op: step.Op.String(),
			A:  a,
			B:  b,
		}
	}
	r.frame(fmt.Sprintf(
		"Готово: расстояние %d. Edit script (%d операций): %s. Каждая операция стоимости 1 увеличивает расстояние на 1, match бесплатен.",
		ev.Distance, len(r.script), levenshteinScriptString(r.script),
	))
}

// startFrame — исходный кадр Run: source/target и полностью неизвестная
// таблица до вычислений.
func (r *levenshteinFrames) startFrame() {
	r.phase = LevenshteinPhaseBase
	r.active = nil
	r.candidates = nil
	r.chosen = ""
	r.frame(fmt.Sprintf(
		"Левенштейн: source из %d rune, target из %d rune. Таблица D размера %d×%d пока не заполнена; сначала вычисляются базовые случаи, затем внутренние ячейки по строкам.",
		len(r.source), len(r.target), len(r.source)+1, len(r.target)+1,
	))
}

// frame собирает самодостаточный кадр (ADR-0002): source/target, полная
// таблица и всё состояние шага. Шаги нумеруются с 1: исходный кадр, по
// кадру на событие и итоговый кадр.
func (r *levenshteinFrames) frame(explanation string) {
	if r.emit == nil {
		return
	}
	r.step++
	r.emit(frame.Frame{
		Step:        r.step,
		Kind:        frame.KindLevenshtein,
		Explanation: explanation,
		Data: LevenshteinSnapshot{
			Source:     append([]string{}, r.source...),
			Target:     append([]string{}, r.target...),
			Table:      levenshteinCopyTable(r.table),
			Phase:      r.phase,
			Active:     r.active,
			Candidates: r.candidates,
			Chosen:     r.chosen,
			Path:       append([]LevenshteinPathStep{}, r.path...),
			Distance:   r.distance,
			Script:     append([]LevenshteinScriptStep{}, r.script...),
		},
	})
}

// levenshteinCopyTable — глубокая копия таблицы; не nil.
func levenshteinCopyTable(src [][]LevenshteinCell) [][]LevenshteinCell {
	out := make([][]LevenshteinCell, len(src))
	for i, row := range src {
		out[i] = append([]LevenshteinCell{}, row...)
	}
	return out
}

// runeStrings — последовательность rune в проволочной форме снимка: каждая
// rune — отдельная строка из одного символа (JSON-safe для любого scalar).
func runeStrings(rs []rune) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = string(r)
	}
	return out
}

// levenshteinStepRunes — rune операции в проволочной форме: A используется
// match/replace/delete, B — match/replace/insert. Отсутствующая rune — "".
// Наличие задаётся операцией, а не нулевой руной: NUL — допустимый scalar.
func levenshteinStepRunes(op dp.Op, a, b rune) (string, string) {
	var outA, outB string
	switch op {
	case dp.Match, dp.Replace:
		outA, outB = string(a), string(b)
	case dp.Delete:
		outA = string(a)
	case dp.Insert:
		outB = string(b)
	}
	return outA, outB
}

// levenshteinInitExplanation — пояснение базовой ячейки.
func levenshteinInitExplanation(ev dp.InitEvent) string {
	switch {
	case ev.I == 0 && ev.J == 0:
		return "Базовая ячейка D[0][0] = 0: преобразование пустого префикса в пустой бесплатно."
	case ev.I == 0:
		return fmt.Sprintf(
			"Базовый случай D[0][%d] = %d: чтобы получить первые %d rune цели из пустого префикса, нужно вставить все %d rune.",
			ev.J, ev.Value, ev.J, ev.J,
		)
	default:
		return fmt.Sprintf(
			"Базовый случай D[%d][0] = %d: чтобы избавиться от первых %d rune источника, нужно удалить все %d rune.",
			ev.I, ev.Value, ev.I, ev.I,
		)
	}
}

// levenshteinOpLabel — русская подпись операции для пояснений.
func levenshteinOpLabel(op dp.Op) string {
	switch op {
	case dp.Match:
		return "совпадение (match)"
	case dp.Replace:
		return "замена (replace)"
	case dp.Insert:
		return "вставка (insert)"
	case dp.Delete:
		return "удаление (delete)"
	default:
		return "неизвестная операция"
	}
}

// levenshteinStepOperands — rune операции для пояснения: « 'a'→'b'»;
// пусто, если операция не задействует rune. Наличие rune задаёт операция,
// а не её значение: NUL — допустимый scalar и печатается как U+0000 (NUL),
// чтобы не исчезнуть из текста.
func levenshteinStepOperands(op dp.Op, a, b rune) string {
	switch op {
	case dp.Match, dp.Replace:
		return fmt.Sprintf(" «%s»→«%s»", levenshteinRuneLabel(a), levenshteinRuneLabel(b))
	case dp.Delete:
		return fmt.Sprintf(" «%s»", levenshteinRuneLabel(a))
	case dp.Insert:
		return fmt.Sprintf(" «%s»", levenshteinRuneLabel(b))
	default:
		return ""
	}
}

// levenshteinRuneLabel — rune для текста пояснения. NUL невидим в строке,
// поэтому печатается явным обозначением; остальные rune — как есть.
func levenshteinRuneLabel(r rune) string {
	if r == 0 {
		return "U+0000 (NUL)"
	}
	return string(r)
}

// levenshteinScriptString — edit script в живой форме: «replace a→b, insert c».
func levenshteinScriptString(steps []LevenshteinScriptStep) string {
	if len(steps) == 0 {
		return "пусто"
	}
	parts := make([]string, len(steps))
	for i, step := range steps {
		parts[i] = step.Op + levenshteinScriptOperands(step.A, step.B)
	}
	return strings.Join(parts, ", ")
}

// levenshteinScriptOperands — rune операции script для пояснения. Rune
// хранится в снимке сырой строкой; для текста NUL печатается видимой
// меткой, остальные rune — как есть.
func levenshteinScriptOperands(a, b string) string {
	switch {
	case a != "" && b != "":
		return fmt.Sprintf(" %s→%s", levenshteinScriptRuneLabel(a), levenshteinScriptRuneLabel(b))
	case a != "":
		return " " + levenshteinScriptRuneLabel(a)
	case b != "":
		return " " + levenshteinScriptRuneLabel(b)
	default:
		return ""
	}
}

// levenshteinScriptRuneLabel — подпись одной rune script. Пустая строка —
// rune операцией не задействована; NUL получает видимое обозначение.
func levenshteinScriptRuneLabel(s string) string {
	if s == "" {
		return ""
	}
	r, _ := utf8.DecodeRuneInString(s)
	return levenshteinRuneLabel(r)
}
