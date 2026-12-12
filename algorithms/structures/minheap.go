package structures

import "github.com/EvgeniiIvanov/algo/algorithms"

// Item — элемент min-кучи: Priority задаёт порядок извлечения, Value —
// полезные данные. Полные дубликаты пар разрешены.
type Item struct {
	Priority int64
	Value    int
}

// less задаёт лексикографический порядок (Priority, Value): меньший
// приоритет идёт раньше, при равном приоритете — меньший Value.
func less(a, b Item) bool {
	if a.Priority != b.Priority {
		return a.Priority < b.Priority
	}
	return a.Value < b.Value
}

// MinHeap — динамическая бинарная min-куча на слайсе. Нулевое значение
// пригодно к использованию; пустая куча корректно возвращает ошибку.
type MinHeap struct {
	data []Item
}

func NewMinHeap() *MinHeap {
	return &MinHeap{}
}

func (h *MinHeap) Len() int {
	return len(h.data)
}

func (h *MinHeap) IsEmpty() bool {
	return h.Len() == 0
}

func (h *MinHeap) Push(item Item) {
	h.push(item, nil)
}

// Items возвращает копию внутреннего массива кучи в порядке кучи (не в
// отсортированном порядке). Копия нужна для снимков состояния, например
// очереди приоритетов в событиях Дейкстры; изменение результата не меняет
// кучу.
func (h *MinHeap) Items() []Item {
	items := make([]Item, len(h.data))
	copy(items, h.data)
	return items
}

func (h *MinHeap) Peek() (Item, error) {
	if len(h.data) == 0 {
		return Item{}, ErrEmptyHeap
	}
	return h.data[0], nil
}

func (h *MinHeap) Pop() (Item, error) {
	return h.pop(nil)
}

// push — общая реализация вставки для тихого и событийного режимов:
// добавление в конец массива и просеивание вверх. Нулевой эмиттер
// отключает события, не меняя результат и порядок шагов.
func (h *MinHeap) push(item Item, em algorithms.Emitter[HeapEvent]) {
	h.data = append(h.data, item)
	emitHeap(em, HeapPush{Index: h.Len() - 1, Item: item})
	h.siftUp(h.Len()-1, em)
}

// pop — общая реализация извлечения минимума для тихого и событийного
// режимов: корень заменяется последним элементом, длина уменьшается, затем
// (при необходимости) выполняется просеивание вниз.
func (h *MinHeap) pop(em algorithms.Emitter[HeapEvent]) (Item, error) {
	if len(h.data) == 0 {
		return Item{}, ErrEmptyHeap
	}
	top := h.data[0]
	last := h.data[len(h.data)-1]
	h.data[0] = last
	h.data = h.data[:len(h.data)-1]

	newLen := h.Len()
	moved := Item{}
	if newLen > 0 {
		moved = last
	}
	emitHeap(em, HeapPop{Item: top, Last: moved, NewLen: newLen})

	if newLen > 1 {
		h.siftDown(0, em)
	}
	return top, nil
}

// siftUp поднимает элемент i к корню, пока он меньше родителя. Сравнения
// и обмены отражаются событиями, если передан эмиттер; HeapSiftUp — только
// для реально выполняющейся фазы (i > 0), тривиальная вставка в корень
// фазы просеивания не имеет.
func (h *MinHeap) siftUp(i int, em algorithms.Emitter[HeapEvent]) {
	if i > 0 {
		emitHeap(em, HeapSiftUp{Index: i})
	}
	for i > 0 {
		parent := (i - 1) / 2
		child, par := h.data[i], h.data[parent]
		l := less(child, par)
		emitHeap(em, HeapCompare{Kind: HeapCompareSiftUp, A: i, B: parent, ItemA: child, ItemB: par, Less: l})
		if !l {
			break
		}
		emitHeap(em, HeapSwap{A: i, B: parent, ItemA: child, ItemB: par})
		h.data[i], h.data[parent] = par, child
		i = parent
	}
}

// siftDown опускает элемент i к листу, пока он больше меньшего из детей.
// При двух детях сначала сравнивается правый ребёнок с левым (выбор
// меньшего), затем выбранный ребёнок — с родителем. События отражают только
// фактически выполняемые сравнения и обмены: для отсутствующего правого
// ребёнка и на выходе из цикла событий нет. Вызывается только для реальной
// фазы (после извлечения осталось больше одного элемента).
func (h *MinHeap) siftDown(i int, em algorithms.Emitter[HeapEvent]) {
	n := len(h.data)
	emitHeap(em, HeapSiftDown{Index: i})
	for {
		left := 2*i + 1
		if left >= n {
			break
		}
		smallest := left
		right := left + 1
		if right < n {
			rl := less(h.data[right], h.data[left])
			emitHeap(em, HeapCompare{Kind: HeapCompareChildren, A: right, B: left, ItemA: h.data[right], ItemB: h.data[left], Less: rl})
			if rl {
				smallest = right
			}
		}
		child, par := h.data[smallest], h.data[i]
		l := less(child, par)
		emitHeap(em, HeapCompare{Kind: HeapCompareChosenChildParent, A: smallest, B: i, ItemA: child, ItemB: par, Less: l})
		if !l {
			break
		}
		emitHeap(em, HeapSwap{A: smallest, B: i, ItemA: child, ItemB: par})
		h.data[i], h.data[smallest] = child, par
		i = smallest
	}
}
