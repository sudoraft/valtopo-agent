package transport

import "errors"

// errorsAs shortens errors.As in tests.
func errorsAs(err error, target any) bool { return errors.As(err, target) }
