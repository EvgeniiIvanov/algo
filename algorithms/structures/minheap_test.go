package structures_test

import (
	"errors"
	"testing"

	"github.com/EvgeniiIvanov/algo/algorithms/structures"
)

// Новая куча пуста, а Peek/Pop возвращают ErrEmptyHeap и нулевой элемент,
// не паникуя и не меняя состояние.
func TestMinHeapEmpty(t *testing.T) {
	h := structures.NewMinHeap()

	if !h.IsEmpty() || h.Len() != 0 {
		t.Fatalf("новая куча: IsEmpty = %v, Len = %d, ожидалось пусто", h.IsEmpty(), h.Len())
	}
	if got, err := h.Peek(); !errors.Is(err, structures.ErrEmptyHeap) || got != (structures.Item{}) {
		t.Fatalf("Peek пустой кучи = (%v, %v), ожидалось (zero, ErrEmptyHeap)", got, err)
	}
	if got, err := h.Pop(); !errors.Is(err, structures.ErrEmptyHeap) || got != (structures.Item{}) {
		t.Fatalf("Pop пустой кучи = (%v, %v), ожидалось (zero, ErrEmptyHeap)", got, err)
	}
	if !h.IsEmpty() || h.Len() != 0 {
		t.Fatalf("после неуспешного Pop: IsEmpty = %v, Len = %d, ожидалось пусто", h.IsEmpty(), h.Len())
	}
}

// Нулевое значение MinHeap пригодно к использованию без конструктора.
func TestMinHeapZeroValueUsable(t *testing.T) {
	var h structures.MinHeap

	first := structures.Item{Priority: 2, Value: 7}
	second := structures.Item{Priority: 1, Value: 3}
	h.Push(first)
	h.Push(second)

	if got, err := h.Peek(); err != nil || got != second {
		t.Fatalf("Peek нулевой кучи = (%v, %v), ожидалось (%v, nil)", got, err, second)
	}
	if got, err := h.Pop(); err != nil || got != second {
		t.Fatalf("Pop нулевой кучи = (%v, %v), ожидалось (%v, nil)", got, err, second)
	}
	if got, err := h.Pop(); err != nil || got != first {
		t.Fatalf("Pop нулевой кучи = (%v, %v), ожидалось (%v, nil)", got, err, first)
	}
	if !h.IsEmpty() {
		t.Fatal("нулевая куча после всех извлечений должна быть пустой")
	}
}

// Один элемент: Peek не удаляет, Pop возвращает его и опустошает кучу.
func TestMinHeapSinglePair(t *testing.T) {
	h := structures.NewMinHeap()
	item := structures.Item{Priority: 7, Value: 9}
	h.Push(item)

	if h.Len() != 1 || h.IsEmpty() {
		t.Fatalf("после Push: Len = %d, IsEmpty = %v, ожидался один элемент", h.Len(), h.IsEmpty())
	}
	if got, err := h.Peek(); err != nil || got != item {
		t.Fatalf("Peek = (%v, %v), ожидалось (%v, nil)", got, err, item)
	}
	if h.Len() != 1 {
		t.Fatalf("Peek не должен удалять элемент: Len = %d", h.Len())
	}
	if got, err := h.Pop(); err != nil || got != item {
		t.Fatalf("Pop = (%v, %v), ожидалось (%v, nil)", got, err, item)
	}
	if !h.IsEmpty() || h.Len() != 0 {
		t.Fatalf("после Pop: IsEmpty = %v, Len = %d, ожидалось пусто", h.IsEmpty(), h.Len())
	}
}

// Порядок лексикографический: меньший priority раньше, при равном priority —
// меньший value. Полные дубликаты допустимы и извлекаются подряд.
func TestMinHeapPopOrderTieBreakAndDuplicates(t *testing.T) {
	h := structures.NewMinHeap()
	for _, item := range []structures.Item{
		{Priority: 2, Value: 1},
		{Priority: 1, Value: 5},
		{Priority: 1, Value: 3},
		{Priority: 2, Value: 0},
		{Priority: 1, Value: 3}, // полный дубликат разрешён
	} {
		h.Push(item)
	}

	want := []structures.Item{
		{Priority: 1, Value: 3},
		{Priority: 1, Value: 3},
		{Priority: 1, Value: 5},
		{Priority: 2, Value: 0},
		{Priority: 2, Value: 1},
	}
	for i, w := range want {
		got, err := h.Pop()
		if err != nil || got != w {
			t.Fatalf("Pop #%d = (%v, %v), ожидалось (%v, nil)", i+1, got, err, w)
		}
	}
	if !h.IsEmpty() {
		t.Fatal("после извлечения всех элементов куча должна быть пустой")
	}
}

// Чередование вставок и извлечений: после каждой операции минимум кучи
// соответствует ожиданиям, инвариант восстанавливается.
func TestMinHeapInterleavedPushPop(t *testing.T) {
	h := structures.NewMinHeap()
	push := func(p int64, v int) {
		h.Push(structures.Item{Priority: p, Value: v})
	}
	pop := func(want structures.Item) {
		got, err := h.Pop()
		if err != nil || got != want {
			t.Fatalf("Pop = (%v, %v), ожидалось (%v, nil)", got, err, want)
		}
	}

	push(5, 1)
	push(3, 2)
	push(4, 0)
	pop(structures.Item{Priority: 3, Value: 2})

	push(1, 9)
	pop(structures.Item{Priority: 1, Value: 9})
	pop(structures.Item{Priority: 4, Value: 0})

	push(2, 2)
	push(2, 1)
	pop(structures.Item{Priority: 2, Value: 1})
	pop(structures.Item{Priority: 2, Value: 2})
	pop(structures.Item{Priority: 5, Value: 1})

	if !h.IsEmpty() {
		t.Fatal("после всех операций куча должна быть пустой")
	}
}
