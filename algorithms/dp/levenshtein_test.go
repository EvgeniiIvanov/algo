package dp_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/EvgeniiIvanov/algo/algorithms/dp"
)

// TestLevenshteinDistanceAndScript проверяет публичный API на характерных
// входах: расстояние, один оптимальный script, его прямое применение и
// равенство стоимости script расстоянию.
func TestLevenshteinDistanceAndScript(t *testing.T) {
	tests := []struct {
		name         string
		source       string
		target       string
		wantDistance int
		wantSteps    []dp.Step
	}{
		{
			name:         "пустые строки",
			source:       "",
			target:       "",
			wantDistance: 0,
			wantSteps:    []dp.Step{},
		},
		{
			name:         "одинаковые строки",
			source:       "abc",
			target:       "abc",
			wantDistance: 0,
			wantSteps: []dp.Step{
				{Op: dp.Match, A: 'a', B: 'a'},
				{Op: dp.Match, A: 'b', B: 'b'},
				{Op: dp.Match, A: 'c', B: 'c'},
			},
		},
		{
			name:         "вставка в середину",
			source:       "ac",
			target:       "abc",
			wantDistance: 1,
			wantSteps: []dp.Step{
				{Op: dp.Match, A: 'a', B: 'a'},
				{Op: dp.Insert, B: 'b'},
				{Op: dp.Match, A: 'c', B: 'c'},
			},
		},
		{
			name:         "удаление из середины",
			source:       "abc",
			target:       "ac",
			wantDistance: 1,
			wantSteps: []dp.Step{
				{Op: dp.Match, A: 'a', B: 'a'},
				{Op: dp.Delete, A: 'b'},
				{Op: dp.Match, A: 'c', B: 'c'},
			},
		},
		{
			name:         "замена",
			source:       "cat",
			target:       "cut",
			wantDistance: 1,
			wantSteps: []dp.Step{
				{Op: dp.Match, A: 'c', B: 'c'},
				{Op: dp.Replace, A: 'a', B: 'u'},
				{Op: dp.Match, A: 't', B: 't'},
			},
		},
		{
			// Регистр не меняется: «A» и «a» — разные rune, поэтому
			// расстояние 1 и единственная правка — замена.
			name:         "регистр различается",
			source:       "A",
			target:       "a",
			wantDistance: 1,
			wantSteps: []dp.Step{
				{Op: dp.Replace, A: 'A', B: 'a'},
			},
		},
		{
			name:         "классический kitten → sitting",
			source:       "kitten",
			target:       "sitting",
			wantDistance: 3,
			wantSteps: []dp.Step{
				{Op: dp.Replace, A: 'k', B: 's'},
				{Op: dp.Match, A: 'i', B: 'i'},
				{Op: dp.Match, A: 't', B: 't'},
				{Op: dp.Match, A: 't', B: 't'},
				{Op: dp.Replace, A: 'e', B: 'i'},
				{Op: dp.Match, A: 'n', B: 'n'},
				{Op: dp.Insert, B: 'g'},
			},
		},
		{
			name:         "supplementary rune — одна единица сравнения",
			source:       "😀a",
			target:       "😀b",
			wantDistance: 1,
			wantSteps: []dp.Step{
				{Op: dp.Match, A: '😀', B: '😀'},
				{Op: dp.Replace, A: 'a', B: 'b'},
			},
		},
		{
			// NFC-«é» (U+00E9) и NFD-«e» + U+0301 — разные последовательности
			// rune: нормализация не выполняется, поэтому расстояние 2.
			name:         "NFC и NFD не нормализуются",
			source:       "é",
			target:       "e\u0301",
			wantDistance: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dp.Levenshtein(tt.source, tt.target)
			if err != nil {
				t.Fatalf("Levenshtein(%q, %q) вернул ошибку: %v", tt.source, tt.target, err)
			}
			if got.Distance != tt.wantDistance {
				t.Errorf("расстояние = %d, ожидалось %d", got.Distance, tt.wantDistance)
			}
			if tt.wantSteps != nil && !reflect.DeepEqual(got.Steps, tt.wantSteps) {
				t.Errorf("script:\n получено %v\n ожидалось %v", got.Steps, tt.wantSteps)
			}

			if applied := applyScript(t, tt.source, got.Steps); applied != tt.target {
				t.Errorf("применение script дало %q, ожидалось %q", applied, tt.target)
			}
			if cost := scriptCost(got.Steps); cost != got.Distance {
				t.Errorf("стоимость script = %d, расстояние = %d", cost, got.Distance)
			}
		})
	}
}

// TestLevenshteinTieBreak фиксирует приоритет диагональ > delete > insert.
func TestLevenshteinTieBreak(t *testing.T) {
	tests := []struct {
		name   string
		source string
		target string
		want   []dp.Step
	}{
		{
			// В ячейке (2,2) все три кандидата равны 2; выбирается диагональ.
			name:   "диагональ важнее delete и insert",
			source: "ab",
			target: "ba",
			want: []dp.Step{
				{Op: dp.Replace, A: 'a', B: 'b'},
				{Op: dp.Replace, A: 'b', B: 'a'},
			},
		},
		{
			// В ячейке (3,3) delete и insert равны 2, диагональ хуже (3);
			// выбирается delete, хотя тот же результат достижим вставкой.
			name:   "delete важнее insert",
			source: "aba",
			target: "bab",
			want: []dp.Step{
				{Op: dp.Insert, B: 'b'},
				{Op: dp.Match, A: 'a', B: 'a'},
				{Op: dp.Match, A: 'b', B: 'b'},
				{Op: dp.Delete, A: 'a'},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dp.Levenshtein(tt.source, tt.target)
			if err != nil {
				t.Fatalf("Levenshtein(%q, %q) вернул ошибку: %v", tt.source, tt.target, err)
			}
			if !reflect.DeepEqual(got.Steps, tt.want) {
				t.Errorf("script:\n получено %v\n ожидалось %v", got.Steps, tt.want)
			}
			if applied := applyScript(t, tt.source, got.Steps); applied != tt.target {
				t.Errorf("применение script дало %q, ожидалось %q", applied, tt.target)
			}
		})
	}
}

func TestLevenshteinRejectsInvalidUTF8(t *testing.T) {
	tests := []struct {
		name   string
		source string
		target string
	}{
		{"невалидная исходная строка", string([]byte{0xff}), "a"},
		{"невалидная целевая строка", "a", string([]byte{0xff})},
		{"обе строки невалидны", string([]byte{0xfe}), string([]byte{0xff})},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dp.Levenshtein(tt.source, tt.target)
			if !errors.Is(err, dp.ErrInvalidUTF8) {
				t.Fatalf("ошибка = %v, ожидалась ErrInvalidUTF8", err)
			}
			if got.Distance != 0 || len(got.Steps) != 0 {
				t.Errorf("при ошибке результат должен быть пустым, получено %+v", got)
			}
		})
	}
}

// applyScript применяет script к source и проверяет, что каждая операция
// читает ожидаемую rune исходной строки; возвращает полученную строку.
func applyScript(t *testing.T, source string, steps []dp.Step) string {
	t.Helper()

	src := []rune(source)
	out := make([]rune, 0, len(src))
	pos := 0

	for n, step := range steps {
		switch step.Op {
		case dp.Match:
			if pos >= len(src) || src[pos] != step.A {
				t.Fatalf("шаг %d (%s): исходная позиция %d не содержит %q", n, step.Op, pos, step.A)
			}
			if step.A != step.B {
				t.Fatalf("шаг %d (match): rune не совпадают: %q и %q", n, step.A, step.B)
			}
			out = append(out, step.A)
			pos++
		case dp.Replace:
			if pos >= len(src) || src[pos] != step.A {
				t.Fatalf("шаг %d (%s): исходная позиция %d не содержит %q", n, step.Op, pos, step.A)
			}
			out = append(out, step.B)
			pos++
		case dp.Delete:
			if pos >= len(src) || src[pos] != step.A {
				t.Fatalf("шаг %d (%s): исходная позиция %d не содержит %q", n, step.Op, pos, step.A)
			}
			pos++
		case dp.Insert:
			out = append(out, step.B)
		default:
			t.Fatalf("шаг %d: неизвестная операция %d", n, step.Op)
		}
	}

	if pos != len(src) {
		t.Fatalf("script прочитал %d из %d rune исходной строки", pos, len(src))
	}
	return string(out)
}

// scriptCost считает число правок стоимости 1; match бесплатен.
func scriptCost(steps []dp.Step) int {
	cost := 0
	for _, step := range steps {
		if step.Op != dp.Match {
			cost++
		}
	}
	return cost
}
