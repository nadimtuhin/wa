package desktop

import (
	"testing"
	"time"
)

func TestSecondSendWaitsForTheFirst(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	releaseFirst, err := waitForTurn()
	if err != nil {
		t.Fatal(err)
	}
	secondStarted := make(chan struct{})
	go func() {
		if releaseSecond, err := waitForTurn(); err == nil {
			releaseSecond()
		}
		close(secondStarted)
	}()

	select {
	case <-secondStarted:
		t.Fatal("the second send did not wait")
	case <-time.After(100 * time.Millisecond):
	}
	releaseFirst()

	select {
	case <-secondStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the second send never got its turn")
	}
}
