// Пакет dp — динамическое программирование на примере расстояния
// Левенштейна. Алгоритм работает по полной таблице (n+1)×(m+1): quiet mode —
// обычная функция, режим наблюдения — те же шаги с типизированными
// событиями в общем Emitter (ADR-0001).
package dp

import (
	"unicode/utf8"

	"github.com/EvgeniiIvanov/algo/algorithms"
)

// Op — операция редактирования в edit script.
type Op uint8

// Операции edit script. Match не является правкой (стоимость 0), остальные
// операции имеют стоимость 1.
const (
	Match Op = iota
	Replace
	Insert
	Delete
)

// String возвращает имя операции для событий, тестов и документации.
func (op Op) String() string {
	switch op {
	case Match:
		return "match"
	case Replace:
		return "replace"
	case Insert:
		return "insert"
	case Delete:
		return "delete"
	default:
		return "unknown"
	}
}

// Step — один шаг edit script в прямом порядке преобразования. A — rune
// исходной строки (Match, Replace, Delete), B — rune целевой строки
// (Match, Replace, Insert).
type Step struct {
	Op Op
	A  rune
	B  rune
}

// EditScript — расстояние Левенштейна и один оптимальный упорядоченный
// script, преобразующий исходную строку в целевую.
type EditScript struct {
	Distance int
	Steps    []Step
}

// Levenshtein возвращает расстояние Левенштейна между a и b и один
// оптимальный edit script. Строки сравниваются по Unicode rune, точно,
// без нормализации и смены регистра; невалидный UTF-8 отклоняется
// ErrInvalidUTF8. Это quiet mode — события не эмитируются.
func Levenshtein(a, b string) (EditScript, error) {
	return LevenshteinWithEmitter(a, b, nil)
}

// LevenshteinWithEmitter — Levenshtein в режиме наблюдения: каждый шаг
// сопровождается событием в emitter (ADR-0001). Результат и семантика те
// же, что в quiet mode; emitter может быть nil.
func LevenshteinWithEmitter(a, b string, emitter algorithms.Emitter[DpEvent]) (EditScript, error) {
	if !utf8.ValidString(a) || !utf8.ValidString(b) {
		return EditScript{}, ErrInvalidUTF8
	}
	return levenshtein([]rune(a), []rune(b), emitter), nil
}

// levenshtein — единственная копия алгоритма: quiet mode — это тот же
// bottom-up проход с nil-эмиттером.
func levenshtein(a, b []rune, emitter algorithms.Emitter[DpEvent]) EditScript {
	n, m := len(a), len(b)

	d := make([][]int, n+1)
	op := make([][]Op, n+1)
	for i := range d {
		d[i] = make([]int, m+1)
		op[i] = make([]Op, m+1)
	}

	d[0][0] = 0
	op[0][0] = Match
	emit(emitter, InitEvent{I: 0, J: 0, Value: 0, Op: Match, FromI: -1, FromJ: -1})
	for j := 1; j <= m; j++ {
		d[0][j] = j
		op[0][j] = Insert
		emit(emitter, InitEvent{I: 0, J: j, Value: j, Op: Insert, FromI: 0, FromJ: j - 1})
	}
	for i := 1; i <= n; i++ {
		d[i][0] = i
		op[i][0] = Delete
		emit(emitter, InitEvent{I: i, J: 0, Value: i, Op: Delete, FromI: i - 1, FromJ: 0})
	}

	for i := 1; i <= n; i++ {
		for j := 1; j <= m; j++ {
			diagOp := Replace
			diagCost := 1
			if a[i-1] == b[j-1] {
				diagOp = Match
				diagCost = 0
			}

			up := d[i-1][j]
			left := d[i][j-1]
			diag := d[i-1][j-1]

			candDel := up + 1
			candIns := left + 1
			candDiag := diag + diagCost

			// Порядок проверки задаёт детерминированный tie-break:
			// диагональ (match/replace), затем delete, затем insert.
			best := candDiag
			bestOp := diagOp
			if candDel < best {
				best, bestOp = candDel, Delete
			}
			if candIns < best {
				best, bestOp = candIns, Insert
			}

			d[i][j] = best
			op[i][j] = bestOp

			emit(emitter, CellEvent{
				I: i, J: j,
				Up: up, Left: left, Diag: diag,
				CandDelete: candDel, CandInsert: candIns, CandDiag: candDiag,
				DiagOp: diagOp,
				Chosen: bestOp,
				Value:  best,
			})
		}
	}

	rev := make([]Step, 0, n+m)
	i, j := n, m
	// rev собирает шаги от (n,m) к (0,0); ниже они разворачиваются
	// в прямой порядок преобразования.
	for i > 0 || j > 0 {
		cur := op[i][j]
		ev := BacktrackEvent{I: i, J: j, Op: cur}
		switch cur {
		case Match:
			ev.A, ev.B = a[i-1], b[j-1]
			ev.NextI, ev.NextJ = i-1, j-1
			rev = append(rev, Step{Op: Match, A: a[i-1], B: b[j-1]})
			i, j = i-1, j-1
		case Replace:
			ev.A, ev.B = a[i-1], b[j-1]
			ev.NextI, ev.NextJ = i-1, j-1
			rev = append(rev, Step{Op: Replace, A: a[i-1], B: b[j-1]})
			i, j = i-1, j-1
		case Delete:
			ev.A = a[i-1]
			ev.NextI, ev.NextJ = i-1, j
			rev = append(rev, Step{Op: Delete, A: a[i-1]})
			i--
		case Insert:
			ev.B = b[j-1]
			ev.NextI, ev.NextJ = i, j-1
			rev = append(rev, Step{Op: Insert, B: b[j-1]})
			j--
		}
		emit(emitter, ev)
	}

	steps := make([]Step, len(rev))
	for k := range rev {
		steps[len(rev)-k-1] = rev[k]
	}

	dist := d[n][m]
	// ResultEvent получает копию Steps: эмиттер может сохранить или
	// изменить событие, не затрагивая возвращаемый EditScript.
	emit(emitter, ResultEvent{Distance: dist, Steps: cloneSteps(steps)})

	return EditScript{Distance: dist, Steps: steps}
}

// cloneSteps копирует шаги, чтобы событие и результат не делили mutable slice.
func cloneSteps(steps []Step) []Step {
	cloned := make([]Step, len(steps))
	copy(cloned, steps)
	return cloned
}

func emit(emitter algorithms.Emitter[DpEvent], event DpEvent) {
	if emitter != nil {
		emitter.Emit(event)
	}
}
