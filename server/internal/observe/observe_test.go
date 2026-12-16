package observe_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/volchanskyi/opengate/server/internal/observe"
)

type recorded struct {
	op string
	ok bool
}

type recorder struct{ calls []recorded }

func (r *recorder) Observe(op string, _ time.Duration, ok bool) {
	r.calls = append(r.calls, recorded{op: op, ok: ok})
}

func TestACallIsReportedUnderItsNameWithWhetherItSucceeded(t *testing.T) {
	t.Parallel()
	failed := errors.New("refused")
	rec := &recorder{}

	got, err := observe.Call(rec, "repo.Get", func() (int, error) { return 7, nil })
	assert.NoError(t, err)
	assert.Equal(t, 7, got)
	_, err = observe.Call(rec, "repo.Get", func() (int, error) { return 0, failed })
	assert.ErrorIs(t, err, failed)
	assert.NoError(t, observe.Call0(rec, "repo.Delete", func() error { return nil }))
	assert.ErrorIs(t, observe.Call0(rec, "repo.Delete", func() error { return failed }), failed)

	assert.Equal(t, []recorded{
		{op: "repo.Get", ok: true}, {op: "repo.Get", ok: false},
		{op: "repo.Delete", ok: true}, {op: "repo.Delete", ok: false},
	}, rec.calls)
}
