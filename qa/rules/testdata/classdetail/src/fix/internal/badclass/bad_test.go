package badclass

import (
	"testing"

	"fix/matrix"
)

func TestInATest(t *testing.T) {
	t.Logf("down: %s", matrix.Class(nil)) // want `a failed call's class printed without its detail`
}
