package workspace

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// WatcherFactory starts watching dir and calls onChange whenever files inside dir change.
// Returning a stop function that releases all watch handles and waits for completion.
type WatcherFactory func(ctx context.Context, dir string, onChange func()) (stop func(), err error)

// MyGoWatcherFactory returns the production WatcherFactory backed by mygo.WatchFiles.
func MyGoWatcherFactory() WatcherFactory {
	return func(ctx context.Context, dir string, onChange func()) (func(), error) {
		watchCtx, cancel := context.WithCancel(ctx)
		w, err := mygo.WatchFiles(watchCtx, dir, mygo.FileWatchOptions{
			HintsOnly: true,
			Recursive: true,
			Debounce:  200 * time.Millisecond,
			MaxDelay:  600 * time.Millisecond,
		})
		if err != nil {
			cancel()
			return nil, err
		}

		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				events, nextErr := w.Next(watchCtx)
				if nextErr != nil {
					if errors.Is(nextErr, io.EOF) || errors.Is(nextErr, context.Canceled) {
						return
					}
					return
				}
				if len(events) > 0 && onChange != nil {
					onChange()
				}
			}
		}()

		var stopOnce sync.Once
		stop := func() {
			stopOnce.Do(func() {
				cancel()
				_ = w.Close()
				<-w.Done()
				wg.Wait()
			})
		}
		return stop, nil
	}
}
