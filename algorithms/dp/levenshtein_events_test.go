package dp_test

import (
	"errors"
	"reflect"
	"testing"
	"unicode/utf8"

	"github.com/EvgeniiIvanov/algo/algorithms/dp"
)

// spyLevenshteinEmitter — тестовый Emitter: собирает события Левенштейна в слайс
// для проверки последовательности шагов.
type spyLevenshteinEmitter []dp.LevenshteinEvent

func (s *spyLevenshteinEmitter) Emit(event dp.LevenshteinEvent) { *s = append(*s, event) }

// TestLevenshteinEventsSequence проверяет значимую последовательность
// событий на маленьком входе: базовые ячейки, две внутренние ячейки,
// backtracking и итог.
func TestLevenshteinEventsSequence(t *testing.T) {
	var spy spyLevenshteinEmitter

	script, err := dp.LevenshteinWithEmitter("a", "ba", &spy)
	if err != nil {
		t.Fatalf("LevenshteinWithEmitter вернул ошибку: %v", err)
	}

	want := []dp.LevenshteinEvent{
		dp.InitEvent{I: 0, J: 0, Value: 0, Op: dp.Match, FromI: -1, FromJ: -1},
		dp.InitEvent{I: 0, J: 1, Value: 1, Op: dp.Insert, FromI: 0, FromJ: 0},
		dp.InitEvent{I: 0, J: 2, Value: 2, Op: dp.Insert, FromI: 0, FromJ: 1},
		dp.InitEvent{I: 1, J: 0, Value: 1, Op: dp.Delete, FromI: 0, FromJ: 0},
		dp.CellEvent{
			I: 1, J: 1,
			Up: 1, Left: 1, Diag: 0,
			CandDelete: 2, CandInsert: 2, CandDiag: 1,
			DiagOp: dp.Replace, Chosen: dp.Replace, Value: 1,
		},
		dp.CellEvent{
			I: 1, J: 2,
			Up: 2, Left: 1, Diag: 1,
			CandDelete: 3, CandInsert: 2, CandDiag: 1,
			DiagOp: dp.Match, Chosen: dp.Match, Value: 1,
		},
		dp.BacktrackEvent{I: 1, J: 2, Op: dp.Match, A: 'a', B: 'a', NextI: 0, NextJ: 1},
		dp.BacktrackEvent{I: 0, J: 1, Op: dp.Insert, B: 'b', NextI: 0, NextJ: 0},
		dp.ResultEvent{
			Distance: 1,
			Steps: []dp.Step{
				{Op: dp.Insert, B: 'b'},
				{Op: dp.Match, A: 'a', B: 'a'},
			},
		},
	}

	if !reflect.DeepEqual([]dp.LevenshteinEvent(spy), want) {
		t.Fatalf("последовательность событий:\n получено %v\n ожидалось %v", []dp.LevenshteinEvent(spy), want)
	}
	if script.Distance != 1 {
		t.Errorf("расстояние = %d, ожидалось 1", script.Distance)
	}
}

// TestLevenshteinEventCounts проверяет, что каждая базовая ячейка получает
// ровно одно событие, каждая внутренняя — ровно одно, backtracking — по
// одному на шаг script, и в конце приходит ровно один результат.
func TestLevenshteinEventCounts(t *testing.T) {
	const source, target = "kitten", "sitting"
	n, m := utf8.RuneCountInString(source), utf8.RuneCountInString(target)

	var spy spyLevenshteinEmitter
	script, err := dp.LevenshteinWithEmitter(source, target, &spy)
	if err != nil {
		t.Fatalf("LevenshteinWithEmitter вернул ошибку: %v", err)
	}

	var bases, cells, backtracks, results int
	seenBases := make(map[[2]int]bool, n+m+1)
	for _, event := range spy {
		switch ev := event.(type) {
		case dp.InitEvent:
			bases++
			key := [2]int{ev.I, ev.J}
			if seenBases[key] {
				t.Errorf("базовая ячейка (%d,%d) встретилась больше одного раза", ev.I, ev.J)
			}
			seenBases[key] = true
		case dp.CellEvent:
			cells++
		case dp.BacktrackEvent:
			backtracks++
		case dp.ResultEvent:
			results++
		default:
			t.Errorf("неизвестный тип события %T", event)
		}
	}

	if bases != n+m+1 || len(seenBases) != n+m+1 {
		t.Errorf("базовых событий %d (уникальных ячеек %d), ожидалось %d",
			bases, len(seenBases), n+m+1)
	}
	if cells != n*m {
		t.Errorf("событий внутренних ячеек %d, ожидалось %d", cells, n*m)
	}
	if backtracks != len(script.Steps) {
		t.Errorf("событий backtracking %d, ожидалось %d (по шагу script)", backtracks, len(script.Steps))
	}
	if results != 1 {
		t.Errorf("итоговых событий %d, ожидалось 1", results)
	}
	if want := n + m + 1 + n*m + len(script.Steps) + 1; len(spy) != want {
		t.Errorf("всего событий %d, ожидалось %d", len(spy), want)
	}
}

// TestLevenshteinQuietAndEmitterAgree проверяет одинаковую семантику
// quiet mode и режима с эмиттером.
func TestLevenshteinQuietAndEmitterAgree(t *testing.T) {
	tests := [][2]string{
		{"", ""},
		{"abc", "abc"},
		{"kitten", "sitting"},
		{"😀a", "😀b"},
		{"é", "e\u0301"},
		{"aba", "bab"},
	}

	for _, tt := range tests {
		t.Run(tt[0]+"→"+tt[1], func(t *testing.T) {
			quiet, quietErr := dp.Levenshtein(tt[0], tt[1])

			var spy spyLevenshteinEmitter
			observed, observedErr := dp.LevenshteinWithEmitter(tt[0], tt[1], &spy)

			if quietErr != nil || observedErr != nil {
				t.Fatalf("ошибки: quiet %v, emitter %v", quietErr, observedErr)
			}
			if !reflect.DeepEqual(quiet, observed) {
				t.Errorf("результаты расходятся:\n quiet   %v\n emitter %v", quiet, observed)
			}

			result, ok := lastResultEvent(spy)
			if !ok {
				t.Fatal("в потоке событий нет ResultEvent")
			}
			if result.Distance != quiet.Distance || !reflect.DeepEqual(result.Steps, quiet.Steps) {
				t.Errorf("ResultEvent расходится с quiet mode: %+v против %+v", result, quiet)
			}
		})
	}
}

// TestResultEventStepsAreIndependent — регрессия: emitter может сохранить
// ResultEvent и изменить его Steps, но возвращённый EditScript не должен
// меняться; обратное направление тоже независимо.
func TestResultEventStepsAreIndependent(t *testing.T) {
	var spy spyLevenshteinEmitter

	script, err := dp.LevenshteinWithEmitter("a", "b", &spy)
	if err != nil {
		t.Fatalf("LevenshteinWithEmitter вернул ошибку: %v", err)
	}
	if len(script.Steps) == 0 {
		t.Fatal("script пуст, нечего проверять")
	}

	result, ok := lastResultEvent(spy)
	if !ok {
		t.Fatal("в потоке событий нет ResultEvent")
	}
	original := append([]dp.Step(nil), script.Steps...)
	if !reflect.DeepEqual(result.Steps, original) {
		t.Fatalf("ResultEvent.Steps = %v, ожидалось %v", result.Steps, original)
	}

	// Мутация сохранённого события не должна менять возвращённый результат.
	result.Steps[0] = dp.Step{Op: dp.Match, A: 'x', B: 'x'}
	if !reflect.DeepEqual(script.Steps, original) {
		t.Errorf("мутация ResultEvent.Steps изменила возвращённый script: %v", script.Steps)
	}

	// Мутация возвращённого результата не должна менять сохранённое событие.
	script.Steps[0] = dp.Step{Op: dp.Delete, A: 'y'}
	if got, want := result.Steps[0], (dp.Step{Op: dp.Match, A: 'x', B: 'x'}); got != want {
		t.Errorf("мутация возвращённого script изменила ResultEvent.Steps: %v, ожидалось %v", got, want)
	}
}

func TestLevenshteinWithEmitterRejectsInvalidUTF8(t *testing.T) {
	var spy spyLevenshteinEmitter

	got, err := dp.LevenshteinWithEmitter(string([]byte{0xff}), "a", &spy)
	if !errors.Is(err, dp.ErrInvalidUTF8) {
		t.Fatalf("ошибка = %v, ожидалась ErrInvalidUTF8", err)
	}
	if got.Distance != 0 || len(got.Steps) != 0 {
		t.Errorf("при ошибке результат должен быть пустым, получено %+v", got)
	}
	if len(spy) != 0 {
		t.Errorf("при ошибке не должно быть событий, получено %d", len(spy))
	}
}

// lastResultEvent возвращает последний ResultEvent из потока событий.
func lastResultEvent(events []dp.LevenshteinEvent) (dp.ResultEvent, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		if result, ok := events[i].(dp.ResultEvent); ok {
			return result, true
		}
	}
	return dp.ResultEvent{}, false
}
