package agent

import (
	"sync"
	"testing"
)

// Closing a watcher while an event is delivered used to panic the API.
func TestHubDispatchDuringUnwatch(t *testing.T) {
	h := NewHub(nil, nil)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 5000; j++ {
				_, stop := h.Watch("job")
				stop()
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 5000; j++ {
				h.dispatch(Event{JobID: "job"})
			}
		}()
	}
	wg.Wait()
	if len(h.subs) != 0 {
		t.Fatalf("watchers left behind: %d", len(h.subs))
	}
}
