package dp

import "errors"

// ErrInvalidUTF8 возвращается, если исходная или целевая строка не является
// валидным UTF-8.
var ErrInvalidUTF8 = errors.New("input is not valid UTF-8")
