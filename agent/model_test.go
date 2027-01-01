package agent

import "testing"

func TestSetModelStartsAfreshOnTheNewModel(t *testing.T) {
	equipped(t)
	first, second := &fakeChatter{}, &fakeChatter{}
	a := New(first, DefaultOptions())
	if _, err := a.Step(t.Context(), "old question"); err != nil {
		t.Fatal(err)
	}
	a.bytesPerToken = 3

	a.SetModel(second, 9000, 700)

	if a.bytesPerToken != 0 || a.opts.ContextWindow != 9000 || a.opts.ReservedOutputTokens != 700 {
		t.Errorf("limits not replaced: %v, %+v", a.bytesPerToken, a.opts)
	}
	if _, err := a.Step(t.Context(), "new question"); err != nil {
		t.Fatal(err)
	}
	if first.calls != 1 || second.calls != 1 || len(second.seen[0]) != 2 {
		t.Errorf("calls %d and %d, new history %v", first.calls, second.calls, second.seen)
	}
}
