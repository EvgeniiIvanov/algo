// События бинарной min-кучи (ADR-0001): каждое событие — атомарный шаг
// операции, достаточный для восстановления массива кучи и построения кадра
// без знания внутренностей структуры. Сравнения и обмены испускаются в том
// порядке, в котором они реально выполняются, и чередуются с мутациями.
package structures

import "github.com/EvgeniiIvanov/algo/algorithms"

// HeapEvent — маркер-интерфейс событий min-кучи (sealed):
// вне пакета свои события реализовать нельзя.
type HeapEvent interface{ isHeapEvent() }

// HeapPush — элемент Item добавлен в конец массива на индекс Index
// (append), до просеивания вверх.
type HeapPush struct {
	Index int  // индекс добавленного элемента
	Item  Item // добавленный элемент
}

// HeapSiftUp — началась реально выполняющаяся фаза просеивания вверх
// от индекса Index. Тривиальная вставка в корень (Index 0) события не даёт.
type HeapSiftUp struct {
	Index int // индекс элемента, который будет подниматься
}

// HeapSiftDown — началась реально выполняющаяся фаза просеивания вниз
// от индекса Index. Тривиальное извлечение (осталось не больше одного
// элемента) просеивания не запускает и события не даёт.
type HeapSiftDown struct {
	Index int // индекс элемента, который будет опускаться
}

// HeapCompareKind — семантический вид сравнения в sift-фазе: избавляет
// наблюдателя от повторного вывода ролей A и B по индексам.
type HeapCompareKind int

const (
	// HeapCompareSiftUp — элемент против родителя при просеивании вверх:
	// A — поднимаемый элемент, B — его родитель.
	HeapCompareSiftUp HeapCompareKind = iota
	// HeapCompareChildren — правый ребёнок против левого при выборе
	// меньшего: A — правый, B — левый.
	HeapCompareChildren
	// HeapCompareChosenChildParent — выбранный ребёнок против родителя:
	// A — ребёнок, B — родитель.
	HeapCompareChosenChildParent
)

// HeapCompare — фактическое сравнение элементов в позициях A и B в том же
// порядке операндов, в котором его выполнил алгоритм:
// Less = less(ItemA, ItemB). Значения — до возможного обмена.
type HeapCompare struct {
	Kind  HeapCompareKind // семантический вид сравнения
	A, B  int             // сравниваемые позиции массива
	ItemA Item            // значение в позиции A
	ItemB Item            // значение в позиции B
	Less  bool            // less(ItemA, ItemB)
}

// HeapSwap — фактический обмен элементов в позициях A и B;
// ItemA и ItemB — значения до обмена.
type HeapSwap struct {
	A, B  int  // обмениваемые позиции массива
	ItemA Item // значение в позиции A до обмена
	ItemB Item // значение в позиции B до обмена
}

// HeapPop — корень Item извлечён. При NewLen > 0 последний элемент Last уже
// перенесён в корень, а длина уже уменьшена до NewLen; событие приходит до
// просеивания вниз. При NewLen == 0 куча опустела, Last нулевой и
// игнорируется.
type HeapPop struct {
	Item   Item // извлечённый минимум (бывший корень)
	Last   Item // элемент, перенесённый в корень (при NewLen > 0)
	NewLen int  // длина кучи после извлечения
}

func (HeapPush) isHeapEvent()     {}
func (HeapSiftUp) isHeapEvent()   {}
func (HeapSiftDown) isHeapEvent() {}
func (HeapCompare) isHeapEvent()  {}
func (HeapSwap) isHeapEvent()     {}
func (HeapPop) isHeapEvent()      {}

// PushWithEmitter — Push в режиме наблюдения (см. ADR-0001): HeapPush после
// добавления в конец, затем (для непустой фазы) HeapSiftUp с событиями
// HeapCompare/HeapSwap каждого реального шага. Поведение и результат — те же,
// что у тихого Push.
func (h *MinHeap) PushWithEmitter(item Item, em algorithms.Emitter[HeapEvent]) {
	h.push(item, em)
}

// PopWithEmitter — Pop в режиме наблюдения: HeapPop сразу после извлечения
// корня и уменьшения длины, затем HeapSiftDown с событиями
// HeapCompare/HeapSwap. Извлечение пустой кучи даёт только ErrEmptyHeap и
// событий не даёт, как тихий Pop.
func (h *MinHeap) PopWithEmitter(em algorithms.Emitter[HeapEvent]) (Item, error) {
	return h.pop(em)
}

// emitHeap вызывает эмиттер, если он передан (nil-check — деталь реализации).
func emitHeap(em algorithms.Emitter[HeapEvent], event HeapEvent) {
	if em == nil {
		return
	}
	em.Emit(event)
}
