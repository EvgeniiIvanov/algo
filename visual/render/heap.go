// Frame Renderer min-кучи: события Push и Pop → кадры kind="heap"
// (ADR-0001 + ADR-0002). Каждый кадр — полный самодостаточный снимок:
// элементы в порядке внутреннего массива, форма полного бинарного дерева
// с индексами и связями родитель/потомки, активная операция, сравниваемая
// пара, фактический обмен, фаза sift up/sift down, извлечённый минимум и
// пояснение на русском. Рендерер не читает внутренности MinHeap: массив
// восстанавливается из тех же событий, что видит учащийся.
package render

import (
	"fmt"

	"github.com/EvgeniiIvanov/algo/algorithms/structures"
	"github.com/EvgeniiIvanov/algo/visual/frame"
)

// Фазы операции в кадре — закрытое множество. Пустая строка — исходный
// кадр Run без активной операции.
const (
	HeapPhasePush     = "push"
	HeapPhaseSiftUp   = "sift-up"
	HeapPhaseSiftDown = "sift-down"
	HeapPhasePop      = "pop"
)

// HeapPair — пара (priority, value) элемента кучи в снимке.
type HeapPair struct {
	Priority int64 `json:"priority"`
	Value    int   `json:"value"`
}

// HeapItemData — элемент внутреннего массива кучи: индекс в массиве и пара.
type HeapItemData struct {
	Index    int   `json:"index"`
	Priority int64 `json:"priority"`
	Value    int   `json:"value"`
}

// HeapNodeData — узел полного бинарного дерева, соответствующего массиву:
// индекс и связи с родителем/потомками (-1 — связи нет) плюс глубина.
type HeapNodeData struct {
	Index    int   `json:"index"`
	Priority int64 `json:"priority"`
	Value    int   `json:"value"`
	Parent   int   `json:"parent"`
	Left     int   `json:"left"`
	Right    int   `json:"right"`
	Depth    int   `json:"depth"`
}

// HeapCompareData — фактическое сравнение шага: позиции A и B и значения
// до возможного обмена в том же порядке, в котором сравнивал алгоритм.
type HeapCompareData struct {
	A     int      `json:"a"`
	B     int      `json:"b"`
	ItemA HeapPair `json:"itemA"`
	ItemB HeapPair `json:"itemB"`
	Less  bool     `json:"less"`
}

// HeapSwapData — фактический обмен шага: позиции A и B и значения до обмена.
type HeapSwapData struct {
	A     int      `json:"a"`
	B     int      `json:"b"`
	ItemA HeapPair `json:"itemA"`
	ItemB HeapPair `json:"itemB"`
}

// HeapSnapshot — снимок min-кучи в кадре kind="heap". Самодостаточен
// (ADR-0002): массив и дерево копируются в каждый кадр, состояние шага
// (активный индекс, фаза, сравнение, обмен, извлечённый минимум) — тоже.
type HeapSnapshot struct {
	Items     []HeapItemData   `json:"items"`     // внутренний массив; не nil: пустая куча — []
	Tree      []HeapNodeData   `json:"tree"`      // полное бинарное дерево массива; не nil
	Active    int              `json:"active"`    // активный индекс шага; -1 — активного нет
	Phase     string           `json:"phase"`     // "push" / "sift-up" / "sift-down" / "pop"; "" — исходный кадр
	Compare   *HeapCompareData `json:"compare"`   // сравниваемая пара шага; nil — шаг без сравнения
	Swap      *HeapSwapData    `json:"swap"`      // фактический обмен шага; nil — шаг без обмена
	Extracted *HeapPair        `json:"extracted"` // извлечённый минимум; nil — шаг без извлечения
	Operation string           `json:"operation"` // имя операции шага; пусто — исходный кадр
}

// HeapRun — Frame Renderer сценария кучи: вставляет пары в порядке ввода,
// затем последовательно извлекает минимум до пустого состояния. На каждое
// событие библиотеки отдаёт кадр в emit; перед операциями — исходный кадр.
func HeapRun(items []structures.Item, emit func(frame.Frame)) {
	r := &heapFrames{
		active: -1,
		emit:   emit,
	}
	r.startFrame(len(items))

	h := structures.NewMinHeap()
	em := heapEmitter{r}
	for _, item := range items {
		h.PushWithEmitter(item, em)
	}
	for !h.IsEmpty() {
		// Куча не пуста, поэтому ошибки извлечения здесь быть не может.
		_, _ = h.PopWithEmitter(em)
	}
}

// HeapFrames — все кадры сценария кучи сразу (удобно для тестов).
func HeapFrames(items []structures.Item) []frame.Frame {
	var frames []frame.Frame
	HeapRun(items, func(f frame.Frame) { frames = append(frames, f) })
	return frames
}

// heapFrames — накапливает состояние между событиями и строит кадры.
type heapFrames struct {
	items     []structures.Item
	active    int
	phase     string
	compare   *HeapCompareData
	swap      *HeapSwapData
	extracted *HeapPair
	operation string
	step      int
	emit      func(frame.Frame)
}

// heapEmitter — адаптер algorithms.Emitter[structures.HeapEvent] к сборщику
// кадров: одно событие → одно изменение состояния и один кадр (ADR-0002).
type heapEmitter struct{ r *heapFrames }

func (e heapEmitter) Emit(ev structures.HeapEvent) {
	switch event := ev.(type) {
	case structures.HeapPush:
		e.r.push(event)
	case structures.HeapSiftUp:
		e.r.siftUp(event)
	case structures.HeapSiftDown:
		e.r.siftDown(event)
	case structures.HeapCompare:
		e.r.compareStep(event)
	case structures.HeapSwap:
		e.r.swapStep(event)
	case structures.HeapPop:
		e.r.pop(event)
	}
}

// heapPair — пара события в проволочной форме снимка.
func heapPair(item structures.Item) HeapPair {
	return HeapPair{Priority: item.Priority, Value: item.Value}
}

// push — новая пара добавлена в конец массива; следующий шаг — sift up.
func (r *heapFrames) push(ev structures.HeapPush) {
	r.items = append(r.items, ev.Item)
	r.active = ev.Index
	r.phase = HeapPhasePush
	r.compare = nil
	r.swap = nil
	r.extracted = nil
	r.operation = fmt.Sprintf("вставка (%d, %d)", ev.Item.Priority, ev.Item.Value)
	r.frame(fmt.Sprintf(
		"Вставляем пару (%d, %d) в конец массива на индекс %d. Инвариант кучи может нарушиться только на пути к корню — просеиваем новый элемент вверх.",
		ev.Item.Priority, ev.Item.Value, ev.Index,
	))
}

// siftUp — началась реальная фаза просеивания вверх от индекса.
func (r *heapFrames) siftUp(ev structures.HeapSiftUp) {
	r.active = ev.Index
	r.phase = HeapPhaseSiftUp
	r.compare = nil
	r.swap = nil
	r.operation = fmt.Sprintf("sift up: индекс %d", ev.Index)
	r.frame(fmt.Sprintf(
		"Просеиваем вверх элемент с индекса %d: сравниваем его с родителем и поднимаем, пока он меньше родителя.",
		ev.Index,
	))
}

// siftDown — началась реальная фаза просеивания вниз от корня.
func (r *heapFrames) siftDown(ev structures.HeapSiftDown) {
	r.active = ev.Index
	r.phase = HeapPhaseSiftDown
	r.compare = nil
	r.swap = nil
	r.operation = fmt.Sprintf("sift down: индекс %d", ev.Index)
	r.frame(fmt.Sprintf(
		"Просеиваем вниз элемент с индекса %d: при двух детях сначала выбираем меньшего ребёнка, затем сравниваем его с родителем и опускаем родителя, пока инвариант нарушен.",
		ev.Index,
	))
}

// compareStep — фактическое сравнение элементов в позициях A и B.
func (r *heapFrames) compareStep(ev structures.HeapCompare) {
	r.compare = &HeapCompareData{
		A:     ev.A,
		B:     ev.B,
		ItemA: heapPair(ev.ItemA),
		ItemB: heapPair(ev.ItemB),
		Less:  ev.Less,
	}
	r.swap = nil
	class := classifyHeapCompare(ev)
	r.active = class.active
	r.operation = fmt.Sprintf("сравнение индексов %d и %d", ev.A, ev.B)
	r.frame(r.compareExplanation(ev, class))
}

// heapCompareClass — единая классификация сравнения: вид, исход Less и
// активная позиция шага. Считается один раз, чтобы подсветка и пояснение не
// определяли роли независимо.
type heapCompareClass struct {
	kind   structures.HeapCompareKind
	less   bool
	active int
}

// classifyHeapCompare — единственное место выбора активной позиции по
// семантическому виду сравнения из события. Sift up всегда подсвечивает A;
// сравнение выбранного ребёнка с родителем — родителя B; при сравнении
// детей активен выбранный ребёнок — правый A при Less, иначе левый B.
func classifyHeapCompare(ev structures.HeapCompare) heapCompareClass {
	switch ev.Kind {
	case structures.HeapCompareChosenChildParent:
		return heapCompareClass{kind: ev.Kind, less: ev.Less, active: ev.B}
	case structures.HeapCompareChildren:
		active := ev.B
		if ev.Less {
			active = ev.A
		}
		return heapCompareClass{kind: ev.Kind, less: ev.Less, active: active}
	default: // structures.HeapCompareSiftUp
		return heapCompareClass{kind: ev.Kind, less: ev.Less, active: ev.A}
	}
}

// compareWithParentPrefix — общий формат сравнения элемента кучи с
// родителем; role — название первого операнда («элемент» / «ребёнка»).
func compareWithParentPrefix(role string, ev structures.HeapCompare) string {
	return fmt.Sprintf(
		"Сравниваем %s (%d, %d) на индексе %d с родителем (%d, %d) на индексе %d: ",
		role, ev.ItemA.Priority, ev.ItemA.Value, ev.A, ev.ItemB.Priority, ev.ItemB.Value, ev.B,
	)
}

// comparePrefix — общий форматируемый префикс описания сравнения: какие
// позиции и значения сравниваются. Концовка текста зависит от классификации.
func (r *heapFrames) comparePrefix(ev structures.HeapCompare, kind structures.HeapCompareKind) string {
	switch kind {
	case structures.HeapCompareSiftUp:
		return compareWithParentPrefix("элемент", ev)
	case structures.HeapCompareChosenChildParent:
		return compareWithParentPrefix("ребёнка", ev)
	default: // structures.HeapCompareChildren
		return fmt.Sprintf(
			"Сравниваем детей: правый (%d, %d) на индексе %d ",
			ev.ItemA.Priority, ev.ItemA.Value, ev.A,
		)
	}
}

// compareExplanation — русское пояснение сравнения по классификации шага.
func (r *heapFrames) compareExplanation(ev structures.HeapCompare, class heapCompareClass) string {
	prefix := r.comparePrefix(ev, class.kind)
	switch class.kind {
	case structures.HeapCompareSiftUp:
		if class.less {
			return prefix + "элемент меньше родителя — поднимаем его обменом."
		}
		return prefix + "элемент не меньше родителя — просеивание вверх останавливается."
	case structures.HeapCompareChosenChildParent:
		if class.less {
			return prefix + "ребёнок меньше — опускаем родителя обменом."
		}
		return prefix + "меньший ребёнок не меньше родителя — просеивание вниз останавливается."
	default: // structures.HeapCompareChildren
		if class.less {
			return prefix + fmt.Sprintf(
				"меньше левого (%d, %d) на индексе %d — выбираем правого как меньшего.",
				ev.ItemB.Priority, ev.ItemB.Value, ev.B,
			)
		}
		return prefix + fmt.Sprintf(
			"не меньше левого (%d, %d) на индексе %d — меньшим остаётся левый.",
			ev.ItemB.Priority, ev.ItemB.Value, ev.B,
		)
	}
}

// swapStep — фактический обмен: массив снимка уже в состоянии после
// обмена, а событие несёт значения до него и подсвечивает обе позиции.
func (r *heapFrames) swapStep(ev structures.HeapSwap) {
	if ev.A >= 0 && ev.A < len(r.items) && ev.B >= 0 && ev.B < len(r.items) {
		r.items[ev.A], r.items[ev.B] = r.items[ev.B], r.items[ev.A]
	}
	r.swap = &HeapSwapData{A: ev.A, B: ev.B, ItemA: heapPair(ev.ItemA), ItemB: heapPair(ev.ItemB)}
	r.compare = nil
	// Активен тот элемент, который продолжает просеивание: при sift up он
	// поднялся на место родителя B, при sift down — опустился на место
	// ребёнка A.
	if r.phase == HeapPhaseSiftUp {
		r.active = ev.B
	} else {
		r.active = ev.A
	}
	r.operation = fmt.Sprintf("обмен %d ↔ %d", ev.A, ev.B)
	r.frame(fmt.Sprintf(
		"Меняем местами элементы на индексах %d и %d: (%d, %d) и (%d, %d). После обмена массив обновлён, а просеивание продолжается от нового положения активного элемента.",
		ev.A, ev.B, ev.ItemA.Priority, ev.ItemA.Value, ev.ItemB.Priority, ev.ItemB.Value,
	))
}

// pop — минимум извлечён; последний элемент уже перенесён в корень, длина
// уменьшена. Просеивание вниз (если оно нужно) будет следующим событием.
func (r *heapFrames) pop(ev structures.HeapPop) {
	if ev.NewLen == 0 {
		r.items = nil
	} else {
		r.items[0] = ev.Last
		r.items = r.items[:ev.NewLen]
	}
	r.extracted = &HeapPair{Priority: ev.Item.Priority, Value: ev.Item.Value}
	r.active = -1
	r.phase = HeapPhasePop
	r.compare = nil
	r.swap = nil
	r.operation = fmt.Sprintf("извлечение (%d, %d)", ev.Item.Priority, ev.Item.Value)

	if ev.NewLen == 0 {
		r.frame(fmt.Sprintf(
			"Извлекаем минимум (%d, %d): это был корень. Куча опустела — после последнего извлечения массив и дерево пусты.",
			ev.Item.Priority, ev.Item.Value,
		))
		return
	}
	r.frame(fmt.Sprintf(
		"Извлекаем минимум (%d, %d): это был корень. Последний элемент (%d, %d) перенесён в корень, длина стала %d; если элементов больше одного, следующим шагом просеиваем корень вниз.",
		ev.Item.Priority, ev.Item.Value, ev.Last.Priority, ev.Last.Value, ev.NewLen,
	))
}

// startFrame — исходный кадр Run: пустая куча и план сценария.
func (r *heapFrames) startFrame(inputLen int) {
	r.frame(fmt.Sprintf(
		"Min-куча: на входе %d элемент(ов). Сначала все пары вставляются в порядке ввода, затем минимум извлекается, пока куча не опустеет. Порядок задаёт пара (priority, value): меньший priority извлекается раньше, при равном — меньший value.",
		inputLen,
	))
}

// frame собирает самодостаточный кадр (ADR-0002): массив, дерево и всё
// состояние шага. Шаги нумеруются с 1: исходный кадр, затем по кадру на
// каждое событие.
func (r *heapFrames) frame(explanation string) {
	if r.emit == nil {
		return
	}
	r.step++
	r.emit(frame.Frame{
		Step:        r.step,
		Kind:        frame.KindHeap,
		Explanation: explanation,
		Data:        r.snapshot(),
	})
}

// snapshot — снимок текущего массива и состояния шага; срезы не nil.
func (r *heapFrames) snapshot() HeapSnapshot {
	items := make([]HeapItemData, len(r.items))
	nodes := make([]HeapNodeData, len(r.items))
	for i, item := range r.items {
		items[i] = HeapItemData{Index: i, Priority: item.Priority, Value: item.Value}

		parent := -1
		if i > 0 {
			parent = (i - 1) / 2
		}
		left := 2*i + 1
		if left >= len(r.items) {
			left = -1
		}
		right := 2*i + 2
		if right >= len(r.items) {
			right = -1
		}
		depth := 0
		for p := i; p > 0; p = (p - 1) / 2 {
			depth++
		}
		nodes[i] = HeapNodeData{
			Index:    i,
			Priority: item.Priority,
			Value:    item.Value,
			Parent:   parent,
			Left:     left,
			Right:    right,
			Depth:    depth,
		}
	}

	return HeapSnapshot{
		Items:     items,
		Tree:      nodes,
		Active:    r.active,
		Phase:     r.phase,
		Compare:   r.compare,
		Swap:      r.swap,
		Extracted: r.extracted,
		Operation: r.operation,
	}
}
