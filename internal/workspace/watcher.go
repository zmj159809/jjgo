package workspace

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// WatcherFactory 启动对 dir 的监听，在目录内文件发生变化时调用 onChange。
// 返回的 stop 函数负责释放全部监听句柄并等待后台协程结束。
type WatcherFactory func(ctx context.Context, dir string, onChange func()) (stop func(), err error)

// MyGoWatcherFactory 返回基于 mygo.WatchFiles 实现的生产环境 WatcherFactory。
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
