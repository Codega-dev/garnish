package field

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestField_GetReturnsLastSet(t *testing.T) {
	f := NewField("alice")
	if got := f.Get(); got != "alice" {
		t.Fatalf("initial Get = %q, want %q", got, "alice")
	}
	f.Set("bob")
	if got := f.Get(); got != "bob" {
		t.Fatalf("after Set Get = %q, want %q", got, "bob")
	}
}

func TestField_ZeroValueUsable(t *testing.T) {
	var f Field[int]
	if got := f.Get(); got != 0 {
		t.Fatalf("zero-value Get = %d, want 0", got)
	}
	f.Set(42)
	if got := f.Get(); got != 42 {
		t.Fatalf("after Set Get = %d, want 42", got)
	}
}

func TestField_SubscribeFiresOnSet(t *testing.T) {
	f := NewField(0)
	var got []int
	f.Subscribe(func(v int) { got = append(got, v) })

	f.Set(1)
	f.Set(2)
	f.Set(3)

	want := []int{1, 2, 3}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d] = %d, want %d", i, got[i], want[i])
		}
	}
}

func TestField_UnsubscribeStopsNotifications(t *testing.T) {
	f := NewField("")
	calls := 0
	unsub := f.Subscribe(func(string) { calls++ })

	f.Set("a")
	if calls != 1 {
		t.Fatalf("after first Set calls=%d, want 1", calls)
	}

	unsub()
	f.Set("b")
	if calls != 1 {
		t.Fatalf("after unsubscribe calls=%d, want still 1", calls)
	}
}

func TestField_UnsubscribeIdempotent(t *testing.T) {
	f := NewField("")
	unsub := f.Subscribe(func(string) {})
	unsub()
	unsub() // must not panic or affect other subscribers
}

func TestField_SubscribeSeesNewValueInCallback(t *testing.T) {
	// Invariant: the new value is observable via Get during the callback.
	f := NewField(0)
	var observed int
	f.Subscribe(func(int) { observed = f.Get() })
	f.Set(99)
	if observed != 99 {
		t.Fatalf("subscriber saw Get()=%d during callback, want 99", observed)
	}
}

func TestField_MultipleSubscribers(t *testing.T) {
	f := NewField(0)
	a, b := 0, 0
	f.Subscribe(func(v int) { a = v })
	f.Subscribe(func(v int) { b = v * 2 })
	f.Set(5)
	if a != 5 || b != 10 {
		t.Fatalf("subscribers got a=%d b=%d, want a=5 b=10", a, b)
	}
}

func TestField_ConcurrentGetSet(t *testing.T) {
	// Run with -race to catch data races on val. We don't assert ordering,
	// just that no race trips and Get always returns *some* legal value.
	f := NewField(0)
	var wg sync.WaitGroup
	const N = 100

	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < N; i++ {
			f.Set(i)
		}
	}()
	go func() {
		defer wg.Done()
		var seen int64
		for i := 0; i < N; i++ {
			atomic.StoreInt64(&seen, int64(f.Get()))
		}
		_ = atomic.LoadInt64(&seen)
	}()
	wg.Wait()
}
