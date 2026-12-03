package btelegram

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"github.com/sirupsen/logrus"
)

const (
	// floodWaitLimit is the longest the bridge waits in total for one call that Telegram
	// asked to slow down. The gateway sends to every bridge from one goroutine, so a wait
	// here holds up all of them.
	floodWaitLimit = 10 * time.Second

	// errSlowmodeWait is Telegram's error for sending too fast in a chat with slow mode.
	errSlowmodeWait = "SLOWMODE_WAIT"
)

var errFloodWaitTooLong = errors.New("telegram asked to wait longer than the bridge waits")

// floodWaiter retries calls that Telegram answers with FLOOD_WAIT or SLOWMODE_WAIT once
// the requested wait is over, as long as the waits for the call stay within its limit.
type floodWaiter struct {
	log   *logrus.Entry
	limit time.Duration
	sleep func(ctx context.Context, d time.Duration) error
}

func newFloodWaiter(log *logrus.Entry) floodWaiter {
	return floodWaiter{log: log, limit: floodWaitLimit, sleep: sleepContext}
}

// Handle implements telegram.Middleware.
func (w floodWaiter) Handle(next tg.Invoker) telegram.InvokeFunc {
	return func(ctx context.Context, input bin.Encoder, output bin.Decoder) error {
		var waited time.Duration

		for {
			err := next.Invoke(ctx, input, output)

			wait, ok := floodWait(err)
			if !ok {
				return err
			}

			method := requestName(input)

			if waited+wait > w.limit {
				w.log.Warnf("Telegram asked to wait %s before calling %s again, longer than the bridge waits (%s): giving up",
					wait, method, w.limit)

				return fmt.Errorf("%w: %w", errFloodWaitTooLong, err)
			}

			w.log.Infof("Telegram asked to wait %s before calling %s again, waiting", wait, method)

			err = w.sleep(ctx, wait)
			if err != nil {
				return err
			}

			waited += wait
		}
	}
}

// floodWait returns how long Telegram asked to wait, for FLOOD_WAIT, FLOOD_PREMIUM_WAIT and
// SLOWMODE_WAIT errors. It waits at least a second, as TDLib does, so a wait of 0 isn't a
// tight retry loop.
func floodWait(err error) (time.Duration, bool) {
	wait, ok := tgerr.AsFloodWait(err)
	if !ok {
		rpcErr, slow := tgerr.AsType(err, errSlowmodeWait)
		if !slow {
			return 0, false
		}

		wait = time.Duration(rpcErr.Argument) * time.Second
	}

	return max(wait, time.Second), true
}

// requestName returns the Telegram method name of a request, for logs.
func requestName(input bin.Encoder) string {
	if named, ok := input.(interface{ TypeName() string }); ok {
		return named.TypeName()
	}

	return fmt.Sprintf("%T", input)
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
