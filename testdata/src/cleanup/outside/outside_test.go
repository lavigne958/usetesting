package outside

import (
	"context"
	"testing"
)

func Test_DefaultFlags(t *testing.T) {
	_ = t.Context()
	_ = context.Background()

	t.Cleanup(func() {
		_ = t.Context() // want `t\.Context\(\) is canceled before Cleanup functions run: use context\.Background\(\) instead`
		_ = context.Background()
	})
}
