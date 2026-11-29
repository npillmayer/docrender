package print

import (
	"errors"
	"fmt"
	"math"
)

var (
	// ErrInvalidInput identifies malformed drawing data or an invalid reference.
	// Constructors return an empty or invalid value and wrap this error.
	ErrInvalidInput = errors.New("print: invalid input")
	// ErrUnsupported identifies an operation, font or paint capability excluded
	// by a target. Neutral constructors do not impose backend capability limits.
	ErrUnsupported = errors.New("print: unsupported by target")
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, fmt.Sprintf(format, args...))
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
