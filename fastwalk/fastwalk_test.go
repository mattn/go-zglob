package fastwalk

import (
	"errors"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFastWalk(t *testing.T) {
	var tmpdir string
	var err error

	if tmpdir, err = ioutil.TempDir("", "zglob"); err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpdir)

	if err = os.Chdir(tmpdir); err != nil {
		t.Fatal(err)
	}

	os.MkdirAll(filepath.Join(tmpdir, "foo/bar/baz"), 0755)
	ioutil.WriteFile(filepath.Join(tmpdir, "foo/bar/baz.txt"), []byte{}, 0644)
	ioutil.WriteFile(filepath.Join(tmpdir, "foo/bar/baz/noo.txt"), []byte{}, 0644)

	cases := []struct {
		path      string
		dir       bool
		triggered bool
	}{
		{path: "foo/bar", dir: true, triggered: false},
		{path: "foo/bar/baz", dir: true, triggered: false},
		{path: "foo/bar/baz.txt", dir: false, triggered: false},
		{path: "foo/bar/baz/noo.txt", dir: false, triggered: false},
	}

	for i, tt := range cases {
		err = FastWalk(tt.path, func(path string, mode os.FileMode) error {
			if path != tt.path {
				return nil
			}

			if tt.dir != mode.IsDir() {
				t.Errorf("expected path %q to be: dir:%v, but got dir:%v", tt.path, tt.dir, mode.IsDir())
			}
			cases[i].triggered = true
			return nil
		})
		if err != nil {
			t.Errorf("error running FastWalk on %q: %v", tt.path, err)
			continue
		}

		if !cases[i].triggered {
			t.Errorf("expected %q to be triggered, but got %v", tt.path, cases[i].triggered)
		}
	}
}

func TestFastWalkTrailingSeparator(t *testing.T) {
	dir, err := ioutil.TempDir("", "fastwalk")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	want := filepath.Join(dir, "file.txt")
	if err := ioutil.WriteFile(want, nil, 0644); err != nil {
		t.Fatal(err)
	}

	// Like a filesystem root, this starting path already ends in a separator.
	var got string
	err = FastWalk(dir+string(os.PathSeparator), func(path string, mode os.FileMode) error {
		if !mode.IsDir() {
			got = path
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestFastWalkCallbackError ensures returning an application error does not
// leave a result-draining goroutine waiting after FastWalk has returned.
func TestFastWalkCallbackError(t *testing.T) {
	root, err := ioutil.TempDir("", "fastwalk-error")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)

	wantErr := errors.New("stop walking")
	before := countFastWalkGoroutines()
	for i := 0; i < 4; i++ {
		err := FastWalk(root, func(string, os.FileMode) error {
			return wantErr
		})
		if err != wantErr {
			t.Fatalf("FastWalk returned %v, want %v", err, wantErr)
		}
	}

	// A worker may still be completing its final return instruction after
	// signaling the WaitGroup. Only count goroutines created by FastWalk
	// and allow the scheduler to finish those returns.
	deadline := time.Now().Add(2 * time.Second)
	for {
		got := countFastWalkGoroutines()
		if got <= before {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("FastWalk left %d additional goroutines after returning errors", got-before)
		}
		time.Sleep(time.Millisecond)
	}
}

func countFastWalkGoroutines() int {
	for size := 4096; ; size *= 2 {
		buf := make([]byte, size)
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			return strings.Count(string(buf[:n]), "\ncreated by github.com/mattn/go-zglob/fastwalk.FastWalk")
		}
	}
}

// TestFastWalkConcurrentCallbackErrors exercises the buffered result channel
// with more child directories than workers. All callbacks must have returned
// by the time the first error is reported to the caller.
func TestFastWalkConcurrentCallbackErrors(t *testing.T) {
	root, err := ioutil.TempDir("", "fastwalk-concurrent-errors")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)

	workers := runtime.NumCPU()
	if workers < 4 {
		workers = 4
	}
	for i := 0; i < workers*2; i++ {
		if err := os.Mkdir(filepath.Join(root, fmt.Sprint(i)), 0755); err != nil {
			t.Fatal(err)
		}
	}
	var active, started int32
	wantErr := errors.New("stop walking")
	ready := make(chan struct{})
	timeout := make(chan struct{})
	timer := time.AfterFunc(5*time.Second, func() { close(timeout) })
	defer timer.Stop()

	err = FastWalk(root, func(path string, mode os.FileMode) error {
		if path == root {
			return nil
		}
		atomic.AddInt32(&active, 1)
		defer atomic.AddInt32(&active, -1)
		if atomic.AddInt32(&started, 1) == int32(workers) {
			close(ready)
		}
		select {
		case <-ready:
			return wantErr
		case <-timeout:
			return errors.New("workers did not reach the callback barrier")
		}
	})
	if err != wantErr {
		t.Fatalf("FastWalk returned %v, want %v", err, wantErr)
	}
	if got := atomic.LoadInt32(&started); got < int32(workers) {
		t.Fatalf("only %d workers entered callbacks, want at least %d", got, workers)
	}
	if got := atomic.LoadInt32(&active); got != 0 {
		t.Fatalf("FastWalk returned with %d callbacks still active", got)
	}
}
