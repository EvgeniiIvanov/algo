package structures_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/EvgeniiIvanov/algo/algorithms/structures"
)

// spyHeapEmitter — тестовый Emitter: собирает события min-кучи в слайс
// для проверки трейса.
type spyHeapEmitter []structures.HeapEvent

func (s *spyHeapEmitter) Emit(event structures.HeapEvent) { *s = append(*s, event) }

// Push стреляет HeapPush после добавления в конец, затем HeapSiftUp и
// фактическими сравнениями/обменами. Сравнение, на котором просеивание
// сразу останавливается, всё равно испускается.
func TestHeapPushEvents(t *testing.T) {
	p1 := structures.Item{Priority: 1}
	p9 := structures.Item{Priority: 9}
	p2 := structures.Item{Priority: 2}
	p3 := structures.Item{Priority: 3}
	want := []structures.HeapEvent{
		structures.HeapPush{Index: 0, Item: p1},
		structures.HeapPush{Index: 1, Item: p9},
		structures.HeapSiftUp{Index: 1},
		structures.HeapCompare{Kind: structures.HeapCompareSiftUp, A: 1, B: 0, ItemA: p9, ItemB: p1, Less: false},
		structures.HeapPush{Index: 2, Item: p2},
		structures.HeapSiftUp{Index: 2},
		structures.HeapCompare{Kind: structures.HeapCompareSiftUp, A: 2, B: 0, ItemA: p2, ItemB: p1, Less: false},
		structures.HeapPush{Index: 3, Item: p3},
		structures.HeapSiftUp{Index: 3},
		structures.HeapCompare{Kind: structures.HeapCompareSiftUp, A: 3, B: 1, ItemA: p3, ItemB: p9, Less: true},
		structures.HeapSwap{A: 3, B: 1, ItemA: p3, ItemB: p9},
		structures.HeapCompare{Kind: structures.HeapCompareSiftUp, A: 1, B: 0, ItemA: p3, ItemB: p1, Less: false},
	}

	h := structures.NewMinHeap()
	var spy spyHeapEmitter
	for _, item := range []structures.Item{p1, p9, p2, p3} {
		h.PushWithEmitter(item, &spy)
	}

	if !reflect.DeepEqual([]structures.HeapEvent(spy), want) {
		t.Fatalf("последовательность событий Push:\n получено %v\n ожидалось %v", []structures.HeapEvent(spy), want)
	}
	if got, err := h.Peek(); err != nil || got != p1 {
		t.Fatalf("Peek после вставок = (%v, %v), ожидалось (%v, nil)", got, err, p1)
	}
}

// При равном priority сравнение идёт по value: меньший value поднимается,
// а события несут фактический результат less(ItemA, ItemB).
func TestHeapPushTieBreakEvents(t *testing.T) {
	hi := structures.Item{Priority: 1, Value: 5}
	lo := structures.Item{Priority: 1, Value: 3}
	want := []structures.HeapEvent{
		structures.HeapPush{Index: 0, Item: hi},
		structures.HeapPush{Index: 1, Item: lo},
		structures.HeapSiftUp{Index: 1},
		structures.HeapCompare{Kind: structures.HeapCompareSiftUp, A: 1, B: 0, ItemA: lo, ItemB: hi, Less: true},
		structures.HeapSwap{A: 1, B: 0, ItemA: lo, ItemB: hi},
	}

	h := structures.NewMinHeap()
	var spy spyHeapEmitter
	h.PushWithEmitter(hi, &spy)
	h.PushWithEmitter(lo, &spy)

	if !reflect.DeepEqual([]structures.HeapEvent(spy), want) {
		t.Fatalf("последовательность событий Push с tie-break:\n получено %v\n ожидалось %v", []structures.HeapEvent(spy), want)
	}
	if got, err := h.Peek(); err != nil || got != lo {
		t.Fatalf("Peek = (%v, %v), ожидалось (%v, nil)", got, err, lo)
	}
}

// Pop: сначала HeapPop (длина уже уменьшена), затем HeapSiftDown только для
// реальной фазы (NewLen > 1). При двух детях сначала сравнивается правый с
// левым, затем выбранный ребёнок с родителем; при одном ребёнке — только
// второе сравнение. Извлечения с NewLen 1 и 0 просеивания не запускают.
func TestHeapPopEvents(t *testing.T) {
	p1 := structures.Item{Priority: 1}
	p9 := structures.Item{Priority: 9}
	p2 := structures.Item{Priority: 2}
	p3 := structures.Item{Priority: 3}

	h := structures.NewMinHeap()
	for _, item := range []structures.Item{p1, p9, p2, p3} {
		h.Push(item) // тихая сборка: событий не даёт
	}

	var spy spyHeapEmitter
	want := []structures.HeapEvent{
		structures.HeapPop{Item: p1, Last: p9, NewLen: 3},
		structures.HeapSiftDown{Index: 0},
		structures.HeapCompare{Kind: structures.HeapCompareChildren, A: 2, B: 1, ItemA: p2, ItemB: p3, Less: true},
		structures.HeapCompare{Kind: structures.HeapCompareChosenChildParent, A: 2, B: 0, ItemA: p2, ItemB: p9, Less: true},
		structures.HeapSwap{A: 2, B: 0, ItemA: p2, ItemB: p9},
		structures.HeapPop{Item: p2, Last: p9, NewLen: 2},
		structures.HeapSiftDown{Index: 0},
		structures.HeapCompare{Kind: structures.HeapCompareChosenChildParent, A: 1, B: 0, ItemA: p3, ItemB: p9, Less: true},
		structures.HeapSwap{A: 1, B: 0, ItemA: p3, ItemB: p9},
		structures.HeapPop{Item: p3, Last: p9, NewLen: 1},
		structures.HeapPop{Item: p9, NewLen: 0},
	}
	for _, w := range []structures.Item{p1, p2, p3, p9} {
		got, err := h.PopWithEmitter(&spy)
		if err != nil || got != w {
			t.Fatalf("PopWithEmitter = (%v, %v), ожидалось (%v, nil)", got, err, w)
		}
	}

	if !reflect.DeepEqual([]structures.HeapEvent(spy), want) {
		t.Fatalf("последовательность событий Pop:\n получено %v\n ожидалось %v", []structures.HeapEvent(spy), want)
	}
}

// Pop пустой кучи — только ErrEmptyHeap, без событий.
func TestHeapPopEmptyNoEvent(t *testing.T) {
	h := structures.NewMinHeap()
	var spy spyHeapEmitter

	if got, err := h.PopWithEmitter(&spy); !errors.Is(err, structures.ErrEmptyHeap) || got != (structures.Item{}) {
		t.Fatalf("PopWithEmitter пустой кучи = (%v, %v), ожидалось (zero, ErrEmptyHeap)", got, err)
	}
	if len(spy) != 0 {
		t.Fatalf("PopWithEmitter пустой кучи не должен давать событий, получено %v", []structures.HeapEvent(spy))
	}
}

// Nil-эмиттер (quiet mode) отключает события, но результат и порядок
// элементов остаются теми же.
func TestHeapWithEmitterQuietMode(t *testing.T) {
	h := structures.NewMinHeap()
	p2 := structures.Item{Priority: 2, Value: 7}
	p1 := structures.Item{Priority: 1, Value: 3}

	h.PushWithEmitter(p2, nil)
	h.PushWithEmitter(p1, nil)

	if got, err := h.Peek(); err != nil || got != p1 {
		t.Fatalf("Peek = (%v, %v), ожидалось (%v, nil)", got, err, p1)
	}
	if got, err := h.PopWithEmitter(nil); err != nil || got != p1 {
		t.Fatalf("PopWithEmitter(nil) = (%v, %v), ожидалось (%v, nil)", got, err, p1)
	}
	if got, err := h.PopWithEmitter(nil); err != nil || got != p2 {
		t.Fatalf("PopWithEmitter(nil) = (%v, %v), ожидалось (%v, nil)", got, err, p2)
	}
	if !h.IsEmpty() {
		t.Fatal("после извлечений куча должна быть пустой")
	}
	if got, err := h.PopWithEmitter(nil); !errors.Is(err, structures.ErrEmptyHeap) || got != (structures.Item{}) {
		t.Fatalf("PopWithEmitter(nil) пустой кучи = (%v, %v), ожидалось (zero, ErrEmptyHeap)", got, err)
	}
}

// itemLess — независимый оракул порядка (Priority, Value) для проверки
// восстановленной из событий кучи; это не код структуры.
func itemLess(a, b structures.Item) bool {
	if a.Priority != b.Priority {
		return a.Priority < b.Priority
	}
	return a.Value < b.Value
}

// heapReplay восстанавливает массив кучи только из событий: HeapPush
// добавляет элемент, HeapSwap меняет местами, HeapPop переносит Last в корень
// и укорачивает массив. Просеивание не повторяется — его шаги уже в событиях.
type heapReplay struct {
	items []structures.Item
}

func (r *heapReplay) apply(events []structures.HeapEvent) {
	for _, event := range events {
		switch e := event.(type) {
		case structures.HeapPush:
			r.items = append(r.items, e.Item)
		case structures.HeapSwap:
			r.items[e.A], r.items[e.B] = r.items[e.B], r.items[e.A]
		case structures.HeapPop:
			if e.NewLen == 0 {
				r.items = nil
				continue
			}
			r.items[0] = e.Last
			r.items = r.items[:e.NewLen]
		}
	}
}

func (r *heapReplay) valid() bool {
	for i := 1; i < len(r.items); i++ {
		if itemLess(r.items[i], r.items[(i-1)/2]) {
			return false
		}
	}
	return true
}

// Поток событий достаточен для восстановления массива кучи без повторения
// алгоритма просеивания: после каждой операции восстановленный массив
// сохраняет инвариант, совпадает по длине и корню с реальной кучей.
func TestHeapEventsReconstructArray(t *testing.T) {
	h := structures.NewMinHeap()
	var replay heapReplay

	check := func(events []structures.HeapEvent) {
		t.Helper()
		replay.apply(events)
		if !replay.valid() {
			t.Fatalf("восстановленный из событий массив нарушает инвариант кучи: %v", replay.items)
		}
		if h.Len() != len(replay.items) {
			t.Fatalf("Len = %d, восстановлено элементов %d", h.Len(), len(replay.items))
		}
		if h.IsEmpty() {
			if len(replay.items) != 0 {
				t.Fatalf("куча пуста, а восстановлено %v", replay.items)
			}
			return
		}
		peek, err := h.Peek()
		if err != nil || peek != replay.items[0] {
			t.Fatalf("Peek = (%v, %v), корень восстановленного массива = %v", peek, err, replay.items[0])
		}
	}

	push := func(p int64, v int) {
		var spy spyHeapEmitter
		h.PushWithEmitter(structures.Item{Priority: p, Value: v}, &spy)
		check(spy)
	}
	pop := func(want structures.Item) {
		var spy spyHeapEmitter
		got, err := h.PopWithEmitter(&spy)
		if err != nil || got != want {
			t.Fatalf("PopWithEmitter = (%v, %v), ожидалось (%v, nil)", got, err, want)
		}
		check(spy)
	}

	push(5, 0)
	push(3, 1)
	push(8, 2)
	push(1, 3)
	push(4, 4)
	pop(structures.Item{Priority: 1, Value: 3})
	push(2, 5)
	push(3, 6)
	pop(structures.Item{Priority: 2, Value: 5})
	pop(structures.Item{Priority: 3, Value: 1})
	push(0, 7)
	pop(structures.Item{Priority: 0, Value: 7})
	pop(structures.Item{Priority: 3, Value: 6})
	pop(structures.Item{Priority: 4, Value: 4})
	pop(structures.Item{Priority: 5, Value: 0})
	pop(structures.Item{Priority: 8, Value: 2})

	if !h.IsEmpty() {
		t.Fatal("после всех извлечений куча должна быть пустой")
	}
}
