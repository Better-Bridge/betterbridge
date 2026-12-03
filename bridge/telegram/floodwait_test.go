package btelegram

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

const testFloodLimit = 10 * time.Second

// fakeInvoker answers calls with errs in turn, then with success.
type fakeInvoker struct {
	errs  []error
	calls int
}

func (f *fakeInvoker) Invoke(_ context.Context, _ bin.Encoder, _ bin.Decoder) error {
	f.calls++
	if f.calls <= len(f.errs) {
		return f.errs[f.calls-1]
	}

	return nil
}

// testWaiter returns a flood waiter that records its waits instead of sleeping.
func testWaiter(waits *[]time.Duration) floodWaiter {
	return floodWaiter{
		log:   logrus.NewEntry(logrus.New()),
		limit: testFloodLimit,
		sleep: func(_ context.Context, d time.Duration) error {
			*waits = append(*waits, d)

			return nil
		},
	}
}

func invokeWith(w floodWaiter, errs ...error) (*fakeInvoker, error) {
	next := &fakeInvoker{errs: errs, calls: 0}
	err := w.Handle(next).Invoke(context.Background(), &tg.MessagesSendMessageRequest{}, nil)

	return next, err
}

func TestFloodWaiterRetriesWithinLimit(t *testing.T) {
	for _, rpcErr := range []error{
		tgerr.New(420, "FLOOD_WAIT_3"),
		tgerr.New(420, "FLOOD_PREMIUM_WAIT_3"),
		tgerr.New(420, "SLOWMODE_WAIT_3"),
	} {
		var waits []time.Duration

		next, err := invokeWith(testWaiter(&waits), rpcErr)
		assert.NoError(t, err, rpcErr.Error())
		assert.Equal(t, 2, next.calls, "%s: retried once after the wait", rpcErr)
		assert.Equal(t, []time.Duration{3 * time.Second}, waits, "%s: waited as asked", rpcErr)
	}
}

func TestFloodWaiterGivesUpPastLimit(t *testing.T) {
	var waits []time.Duration

	tooLong := tgerr.New(420, "FLOOD_WAIT_11")

	next, err := invokeWith(testWaiter(&waits), tooLong)
	assert.ErrorIs(t, err, errFloodWaitTooLong)
	assert.True(t, tgerr.Is(err, tgerr.ErrFloodWait), "the Telegram error is kept")
	assert.Equal(t, 1, next.calls, "not retried")
	assert.Empty(t, waits, "no wait longer than the limit")
}

func TestFloodWaiterLimitCountsAllWaits(t *testing.T) {
	var waits []time.Duration

	next, err := invokeWith(testWaiter(&waits), tgerr.New(420, "FLOOD_WAIT_6"), tgerr.New(420, "FLOOD_WAIT_6"))
	assert.ErrorIs(t, err, errFloodWaitTooLong)
	assert.Equal(t, 2, next.calls)

	var total time.Duration
	for _, wait := range waits {
		total += wait
	}

	assert.LessOrEqual(t, total, testFloodLimit, "the waits of one call stay within the limit")
}

func TestFloodWaiterWaitsAtLeastASecond(t *testing.T) {
	var waits []time.Duration

	_, err := invokeWith(testWaiter(&waits), tgerr.New(420, "FLOOD_WAIT_0"))
	assert.NoError(t, err)
	assert.Equal(t, []time.Duration{time.Second}, waits)
}

func TestFloodWaiterPassesOtherErrors(t *testing.T) {
	var waits []time.Duration

	other := tgerr.New(400, "CHAT_WRITE_FORBIDDEN")

	next, err := invokeWith(testWaiter(&waits), other)
	assert.Equal(t, other, err, "other errors are returned unchanged")
	assert.Equal(t, 1, next.calls)
	assert.Empty(t, waits)
}

func TestFloodWaiterStopsWhenCancelled(t *testing.T) {
	w := newFloodWaiter(logrus.NewEntry(logrus.New()))
	next := &fakeInvoker{errs: []error{tgerr.New(420, "FLOOD_WAIT_5")}, calls: 0}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := w.Handle(next).Invoke(ctx, &tg.MessagesSendMessageRequest{}, nil)
	assert.True(t, errors.Is(err, context.Canceled), "a cancelled call doesn't wait out the flood wait")
	assert.Equal(t, 1, next.calls)
}
