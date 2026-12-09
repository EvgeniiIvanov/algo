// Обработчик Run расстояния Левенштейна: вход — обязательные query-параметры
// source и target (присутствующий пустой параметр валиден). Тонкий
// обработчик по шаблону handleDijkstra: парсинг → валидация → кадры →
// runStreaming. Невалидный UTF-8, одиночная UTF-16 surrogate, превышение
// лимита 20 rune, отсутствующий или повторённый параметр отвергаются до
// начала SSE (400 вместо частично начатого потока).
package server

import (
	"fmt"
	"net/http"
	"net/url"
	"unicode/utf8"

	"github.com/EvgeniiIvanov/algo/visual/frame"
	"github.com/EvgeniiIvanov/algo/visual/render"
)

// maxLevenshteinRunes — предел визуального Run на каждую строку (в rune,
// не байтах). Библиотечный алгоритм лимита не имеет.
const maxLevenshteinRunes = 20

// handleLevenshtein — Run Левенштейна: на выходе SSE-поток кадров
// kind="levenshtein" (исходный кадр + кадр на событие + итоговый кадр).
func handleLevenshtein(w http.ResponseWriter, r *http.Request) {
	source, target, err := parseLevenshteinInput(r)
	if err != nil {
		writeError(w, err)
		return
	}

	// Кадры собираем до начала SSE: ошибка рендерера (защитный fallback)
	// обязана стать обычным 400-ответом, а не молча оборвать поток. Поток
	// ограничен mn+2m+2n+3 кадрами, поэтому предвычисление дёшево.
	frames, err := render.LevenshteinFrames(source, target)
	if err != nil {
		writeError(w, fmt.Errorf("рендерер Левенштейна отклонил вход: %w", err))
		return
	}

	runStreaming(w, r, func(emit func(frame.Frame)) {
		for _, f := range frames {
			emit(f)
		}
	})
}

// parseLevenshteinInput — разбирает и валидирует source и target до Run:
// каждый параметр обязан присутствовать ровно один раз; пустое значение
// валидно. Каждая строка — валидный UTF-8 без одиночных UTF-16 surrogate
// (UTF-8-валидность их уже исключает — проверка явная ради симметрии с
// фронтендом) и не более 20 rune.
func parseLevenshteinInput(r *http.Request) (string, string, error) {
	q := r.URL.Query()
	source, err := parseLevenshteinText(q, "source")
	if err != nil {
		return "", "", err
	}
	target, err := parseLevenshteinText(q, "target")
	if err != nil {
		return "", "", err
	}
	return source, target, nil
}

// parseLevenshteinText — один обязательный строковый параметр.
func parseLevenshteinText(q url.Values, name string) (string, error) {
	raw, present, err := querySingle(q, name)
	if err != nil {
		return "", err
	}
	if !present {
		return "", fmt.Errorf("параметр %s обязателен: строка до %d rune; пустая строка валидна", name, maxLevenshteinRunes)
	}
	if err := validateLevenshteinText(raw, name); err != nil {
		return "", err
	}
	return raw, nil
}

// validateLevenshteinText — UTF-8/scalar-валидность и лимит rune. Одиночная
// UTF-16 surrogate не является Unicode scalar value и не может быть
// валидным UTF-8; явная проверка сохраняет зеркальность с фронтендом.
func validateLevenshteinText(raw, name string) error {
	if !utf8.ValidString(raw) {
		return fmt.Errorf("параметр %s должен быть валидным UTF-8 без одиночных UTF-16 surrogate", name)
	}
	for _, r := range raw {
		if r >= 0xD800 && r <= 0xDFFF {
			return fmt.Errorf("параметр %s содержит одиночную UTF-16 surrogate: допустимы только Unicode scalar values", name)
		}
	}
	if n := utf8.RuneCountInString(raw); n > maxLevenshteinRunes {
		return fmt.Errorf("параметр %s содержит %d rune: визуальный Run принимает не более %d rune на строку", name, n, maxLevenshteinRunes)
	}
	return nil
}
