package dp

// LevenshteinEvent — маркер-интерфейс событий расстояния Левенштейна
// (sealed): вне пакета свои события реализовать нельзя.
type LevenshteinEvent interface{ isLevenshteinEvent() }

// InitEvent — присвоение базовой ячейки таблицы: (0,0), первая строка или
// первый столбец. FromI/FromJ указывают ячейку, из которой получено
// значение; для (0,0) это (-1,-1).
type InitEvent struct {
	I, J  int
	Value int
	Op    Op
	FromI int
	FromJ int
}

// CellEvent — вычисление внутренней ячейки (i,j > 0): значения трёх
// соседних ячеек, стоимости трёх кандидатов, операция диагонали и
// выбранный минимум.
type CellEvent struct {
	I, J int

	Up, Left, Diag int
	CandDelete     int
	CandInsert     int
	CandDiag       int
	DiagOp         Op

	Chosen Op
	Value  int
}

// BacktrackEvent — шаг обратного прохода из ячейки (I,J): выбранная
// операция, её rune (A — исходная, B — целевая) и следующая ячейка
// (NextI,NextJ). Проход завершается в (0,0).
type BacktrackEvent struct {
	I, J         int
	Op           Op
	A, B         rune
	NextI, NextJ int
}

// ResultEvent — итог алгоритма: расстояние и edit script в прямом порядке
// преобразования. Steps — копия, не разделяющая backing array с возвращаемым
// EditScript.
type ResultEvent struct {
	Distance int
	Steps    []Step
}

func (InitEvent) isLevenshteinEvent()      {}
func (CellEvent) isLevenshteinEvent()      {}
func (BacktrackEvent) isLevenshteinEvent() {}
func (ResultEvent) isLevenshteinEvent()    {}
