package basic

import (
	"context"
	"testing"
)

func Test_Cleanup_FuncLit(t *testing.T) {
	t.Cleanup(func() {
		_ = t.Context() // want `t\.Context\(\) is canceled before Cleanup functions run: use context\.Background\(\) instead`
		_ = context.Background()
		_ = context.TODO()
	})
}

func Benchmark_Cleanup_FuncLit(b *testing.B) {
	b.Cleanup(func() {
		_ = b.Context() // want `b\.Context\(\) is canceled before Cleanup functions run: use context\.Background\(\) instead`
		_ = context.Background()
	})
}

func helper(tb testing.TB) {
	tb.Cleanup(func() {
		_ = tb.Context() // want `tb\.Context\(\) is canceled before Cleanup functions run: use context\.Background\(\) instead`
		_ = context.TODO()
	})
}

type suite struct {
	t *testing.T
}

func (s *suite) teardown() {
	_ = s.t.Context() // want `s\.t\.Context\(\) is canceled before Cleanup functions run: use context\.Background\(\) instead`
	_ = context.Background()
}

func (s *suite) notCleanup() {
	_ = s.t.Context()
	_ = context.Background()
}

var global *testing.T

func namedCleanup() {
	_ = global.Context() // want `global\.Context\(\) is canceled before Cleanup functions run: use context\.Background\(\) instead`
	_ = context.Background()
}

func Test_Cleanup_Named(t *testing.T) {
	s := &suite{t: t}
	t.Cleanup(s.teardown)
	t.Cleanup(namedCleanup)

	_ = context.Background() // want `context\.Background\(\) could be replaced by t\.Context\(\) in .+`
}

func Test_Cleanup_LocalVar(t *testing.T) {
	cleanup := func() {
		_ = t.Context() // want `t\.Context\(\) is canceled before Cleanup functions run: use context\.Background\(\) instead`
		_ = context.Background()
	}
	t.Cleanup(cleanup)
}

func Test_Cleanup_Nested(t *testing.T) {
	t.Cleanup(func() {
		done := make(chan struct{})
		go func() {
			defer close(done)
			_ = t.Context() // want `t\.Context\(\) is canceled before Cleanup functions run: use context\.Background\(\) instead`
			_ = context.Background()
		}()
		<-done

		t.Cleanup(func() {
			_ = t.Context() // want `t\.Context\(\) is canceled before Cleanup functions run: use context\.Background\(\) instead`
		})

		// A function with a testing parameter is a new test function: its own t.Context() is valid.
		func(t *testing.T) {
			_ = t.Context()
			_ = context.Background() // want `context\.Background\(\) could be replaced by t\.Context\(\) in .+`
		}(t)
	})
}

func Test_Cleanup_Struct(t *testing.T) {
	s := struct{ t *testing.T }{t: t}
	_ = s
	t.Cleanup(func() {
		_ = s.t.Context() // want `s\.t\.Context\(\) is canceled before Cleanup functions run: use context\.Background\(\) instead`
	})
}

func Test_Outside(t *testing.T) {
	_ = t.Context()
	_ = context.Background() // want `context\.Background\(\) could be replaced by t\.Context\(\) in .+`
	_ = context.TODO()       // want `context\.TODO\(\) could be replaced by t\.Context\(\) in .+`

	defer func() {
		_ = context.Background() // want `context\.Background\(\) could be replaced by t\.Context\(\) in .+`
	}()

	t.Run("sub", func(t *testing.T) {
		_ = context.Background() // want `context\.Background\(\) could be replaced by t\.Context\(\) in .+`
	})
}
