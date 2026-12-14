package task_test

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/xtls/xray-core/common"
	. "github.com/xtls/xray-core/common/task"
)

func TestPeriodicTaskStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		value := 0
		task := &Periodic{
			Interval: 2 * time.Second,
			Execute: func() error {
				value++
				return nil
			},
		}
		check := func(want int) {
			t.Helper()
			synctest.Wait()
			if value != want {
				t.Fatalf("got %d executions, want %d", value, want)
			}
		}
		common.Must(task.Start())
		time.Sleep(5 * time.Second)
		common.Must(task.Close())
		check(3)
		time.Sleep(4 * time.Second)
		check(3)
		common.Must(task.Start())
		time.Sleep(3 * time.Second)
		check(5)
		common.Must(task.Close())
	})
}

func TestPeriodicRestartDuringExecution(t *testing.T) {
	for _, oldErr := range []error{nil, errors.New("old execution failed")} {
		synctest.Test(t, func(t *testing.T) {
			calls := 0
			release := make(chan struct{})
			task := &Periodic{Interval: time.Second, Execute: func() error {
				calls++
				if calls == 1 {
					<-release
					return oldErr
				}
				return nil
			}}
			first := make(chan error, 1)
			go func() { first <- task.Start() }()
			synctest.Wait()
			common.Must(task.Close())
			common.Must(task.Start())
			defer task.Close()
			close(release)
			if err := <-first; err != oldErr {
				t.Fatalf("first Start: got %v, want %v", err, oldErr)
			}
			time.Sleep(1500 * time.Millisecond)
			synctest.Wait()
			if calls != 3 {
				t.Fatalf("after restart got %d executions, want 3", calls)
			}
		})
	}
}
