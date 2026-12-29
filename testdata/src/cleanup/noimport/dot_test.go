package noimport

import (
	. "context"
	"testing"
)

func Test_Cleanup_Dot(t *testing.T) {
	t.Cleanup(func() {
		_ = t.Context() // want `t\.Context\(\) is canceled before Cleanup functions run: use context\.Background\(\) instead`
		_ = Background()
	})
}
