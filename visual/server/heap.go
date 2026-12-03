// Обработчик Run min-кучи: вход — query-параметр items, пары
// «priority value» по одной на строку. Тонкий обработчик по шаблону
// handleGraph: парсинг → валидация → runStreaming. Все отклонения входа —
// отсутствующий или повторный items, неверное число полей, нецелые и
// вне-диапазона значения, превышение лимита элементов — отвергаются до
// начала SSE (400 вместо частично начатого потока).
package server

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/EvgeniiIvanov/algo/algorithms/structures"
	"github.com/EvgeniiIvanov/algo/visual/frame"
	"github.com/EvgeniiIvanov/algo/visual/render"
)

// Лимиты визуального Run кучи — safety bounds обозримого кадра и потока
// кадров. Это границы визуализации, не библиотечной min-кучи.
const (
	maxHeapItems = 20
	heapValueMin = -1_000_000
	heapValueMax = 1_000_000
)

// handleHeap — Run min-кучи: на выходе SSE-поток кадров kind="heap"
// (исходный кадр + кадр на каждое событие вставок и извлечений).
func handleHeap(w http.ResponseWriter, r *http.Request) {
	items, err := parseHeapItems(r)
	if err != nil {
		writeError(w, err)
		return
	}

	runStreaming(w, r, func(emit func(frame.Frame)) {
		render.HeapRun(items, emit)
	})
}

// parseHeapItems — разбирает и валидирует items до Run: пары
// «priority value» по одной на строку (URL-кодированный перевод строки);
// пустые строки игнорируются, пустое значение параметра — пустой сценарий.
// Оба поля — целые в диапазоне -1_000_000..1_000_000; элементов — не более
// 20. Повторный параметр — ошибка.
func parseHeapItems(r *http.Request) ([]structures.Item, error) {
	raw, present, err := querySingle(r.URL.Query(), "items")
	if err != nil {
		return nil, err
	}
	if !present {
		return nil, fmt.Errorf("параметр items обязателен: пары «priority value» по одной на строку, например «3 5»; пустая строка — пустой сценарий")
	}

	var items []structures.Item
	for i, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue // пустая строка — не элемент
		}
		lineNo := i + 1
		if len(fields) != 2 {
			return nil, fmt.Errorf("строка %d: ожидается ровно два числа «priority value», получено %q", lineNo, line)
		}
		priority, err := strconv.Atoi(fields[0])
		if err != nil {
			return nil, fmt.Errorf("строка %d: не удалось разобрать %q как целое число: priority — одно целое число", lineNo, fields[0])
		}
		value, err := strconv.Atoi(fields[1])
		if err != nil {
			return nil, fmt.Errorf("строка %d: не удалось разобрать %q как целое число: value — одно целое число", lineNo, fields[1])
		}
		if priority < heapValueMin || priority > heapValueMax {
			return nil, fmt.Errorf("строка %d: priority %d вне диапазона %d..%d", lineNo, priority, heapValueMin, heapValueMax)
		}
		if value < heapValueMin || value > heapValueMax {
			return nil, fmt.Errorf("строка %d: value %d вне диапазона %d..%d", lineNo, value, heapValueMin, heapValueMax)
		}
		if len(items) == maxHeapItems {
			return nil, fmt.Errorf("элементов больше %d: первая лишняя пара — на строке %d; разрешено не более %d элементов", maxHeapItems, lineNo, maxHeapItems)
		}
		items = append(items, structures.Item{Priority: int64(priority), Value: value})
	}
	return items, nil
}
