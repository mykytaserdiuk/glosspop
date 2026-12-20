package main

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestBusyFlag(t *testing.T) {
	var b busyFlag
	if !b.tryStart() {
		t.Fatal("first tryStart = false, want true")
	}
	if b.tryStart() {
		t.Fatal("second tryStart while busy = true, want false")
	}
	b.done()
	if !b.tryStart() {
		t.Fatal("tryStart after done = false, want true")
	}
}

func TestBusyFlagConcurrent(t *testing.T) {
	var b busyFlag
	var won atomic.Int32
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if b.tryStart() {
				won.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := won.Load(); got != 1 {
		t.Fatalf("callers let in = %d, want 1", got)
	}
}
