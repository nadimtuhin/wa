package desktop

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// showing returns a search that shows each count of results in turn, then keeps showing the last.
func showing(counts ...int) func() ([]searchResult, error) {
	return func() ([]searchResult, error) {
		count := counts[0]
		if len(counts) > 1 {
			counts = counts[1:]
		}
		results := make([]searchResult, count)
		for index := range results {
			results[index] = searchResult{label: "Helper", preview: "last message"}
		}
		return results, nil
	}
}

func TestTwoDifferentChatsAreRefusedEvenIfOneGoesAway(t *testing.T) {
	looks := 0
	look := func() ([]searchResult, error) {
		looks++
		helper := searchResult{label: "Helper", preview: "last message"}
		if looks == 1 {
			return []searchResult{helper, {label: "Helper", preview: "private words"}}, nil
		}
		return []searchResult{helper}, nil
	}

	_, err := waitForSingleResult(look, "Helper", 200*time.Millisecond, 10*time.Millisecond)

	if err == nil || strings.Contains(err.Error(), "private words") {
		t.Errorf("err = %v, want a refusal without message text", err)
	}
}

func TestSearchMustSettleOnOneResult(t *testing.T) {
	const limit, steadyFor = 300 * time.Millisecond, 40 * time.Millisecond
	cases := map[string]struct {
		look      func() ([]searchResult, error)
		wantError string
	}{
		"one":                     {showing(1), ""},
		"late":                    {showing(0, 1), ""},
		"second one goes away":    {showing(1, 2, 1), ""},
		"second one stays":        {showing(2), "more than one"},
		"second one appears late": {showing(1, 2), "more than one"},
		"none":                    {showing(0), "did not find"},
		"unreadable":              {func() ([]searchResult, error) { return nil, errors.New("busy") }, "busy"},
	}
	for name, c := range cases {
		_, err := waitForSingleResult(c.look, "Helper", limit, steadyFor)

		if c.wantError == "" && err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if c.wantError != "" && (err == nil || !strings.Contains(err.Error(), c.wantError)) {
			t.Errorf("%s: err = %v, want %q", name, err, c.wantError)
		}
	}
}
