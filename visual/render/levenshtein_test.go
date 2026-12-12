// Тесты экспортированного контракта Frame Renderer Левенштейна:
// невалидный UTF-8 отвергается ошибкой до первого кадра, корректный вход
// по-прежнему даёт последовательность кадров (docs/SPEC.md, Unicode и кадры).
package render_test

import (
	"errors"
	"testing"

	"github.com/EvgeniiIvanov/algo/algorithms/dp"
	"github.com/EvgeniiIvanov/algo/visual/frame"
	"github.com/EvgeniiIvanov/algo/visual/render"
)

// invalidUTF8 — сырой невалидный байт: не Unicode scalar value.
const invalidUTF8 = "\xff"

func TestLevenshteinRunInvalidUTF8EmitsNoFrames(t *testing.T) {
	cases := []struct {
		name           string
		source, target string
	}{
		{name: "невалидный source", source: invalidUTF8, target: "abc"},
		{name: "невалидный target", source: "abc", target: invalidUTF8},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			frames := 0
			err := render.LevenshteinRun(tc.source, tc.target, func(_ frame.Frame) {
				frames++
			})
			if !errors.Is(err, dp.ErrInvalidUTF8) {
				t.Fatalf("LevenshteinRun(%q, %q) = %v, ожидалась ошибка ErrInvalidUTF8", tc.source, tc.target, err)
			}
			if frames != 0 {
				t.Fatalf("LevenshteinRun(%q, %q) вызвала callback %d раз до ошибки, ожидалось 0", tc.source, tc.target, frames)
			}
		})
	}
}

func TestLevenshteinFramesInvalidUTF8ReturnsNoFrames(t *testing.T) {
	frames, err := render.LevenshteinFrames(invalidUTF8, "abc")
	if !errors.Is(err, dp.ErrInvalidUTF8) {
		t.Fatalf("LevenshteinFrames с невалидным UTF-8 = (%d кадров, %v), ожидалась ErrInvalidUTF8", len(frames), err)
	}
	if frames != nil {
		t.Fatalf("LevenshteinFrames с невалидным UTF-8 вернула %d кадров, ожидалось nil", len(frames))
	}
}

func TestLevenshteinRunValidInputEmitsFrames(t *testing.T) {
	var frames []frame.Frame
	err := render.LevenshteinRun("kitten", "sitting", func(f frame.Frame) {
		frames = append(frames, f)
	})
	if err != nil {
		t.Fatalf("LevenshteinRun с валидным UTF-8 вернула ошибку: %v", err)
	}
	if len(frames) == 0 {
		t.Fatal("LevenshteinRun с валидным UTF-8 не построила ни одного кадра")
	}
	if frames[0].Step != 1 || frames[0].Kind != frame.KindLevenshtein {
		t.Fatalf("первый кадр = %+v, ожидался шаг 1 kind=%q", frames[0], frame.KindLevenshtein)
	}
}
