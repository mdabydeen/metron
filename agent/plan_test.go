package agent

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/llm"
	"github.com/mdabydeen/metron/tools"
)

func TestPlanModeWithdrawsEveryToolThatCanChangeThings(t *testing.T) {
	a, fake, _ := checkedAgent(t, 0, answer("ok"), edit("", "good\n"),
		toolCall("run_command", map[string]any{"command": "check"}), answer("I would create it"))
	if _, err := a.Step(t.Context(), "remember this"); err != nil {
		t.Fatal(err)
	}
	a.SetPlanMode(true)
	if _, err := a.Step(t.Context(), "write it"); err != nil {
		t.Fatal(err)
	}

	offered, _ := a.AdvertisedTools()
	for _, name := range changingTools {
		if slices.Contains(offered, name) {
			t.Errorf("%s is still offered", name)
		}
	}
	if len(fake.tools) != len(offered) || !slices.Contains(offered, tools.ToolViewSlice) {
		t.Errorf("%d schemas sent for %v", len(fake.tools), offered)
	}
	if _, err := os.Stat("a.txt"); !os.IsNotExist(err) {
		t.Error("a file was written in plan mode")
	}
	refusals := 0
	for _, m := range a.messages {
		if m.Role == "tool" && strings.Contains(m.Content, "off in plan mode") {
			refusals++
		}
	}
	if refusals != 2 {
		t.Errorf("%d refusals, want both calls refused", refusals)
	}
}

func TestPlanModeKeepsTheConversation(t *testing.T) {
	equipped(t)
	a := New(&fakeChatter{}, DefaultOptions())
	before, prompt := len(a.advertised), a.messages[0].Content
	a.messages = append(a.messages, llm.Message{Role: "user", Content: "hi"})

	a.SetPlanMode(true)
	if !a.PlanMode() || !strings.Contains(a.messages[0].Content, planPrompt) || a.messages[len(a.messages)-1].Content != "hi" {
		t.Errorf("messages = %+v", a.messages)
	}
	a.SetPlanMode(false)
	if a.PlanMode() || len(a.advertised) != before || a.messages[0].Content != prompt || len(a.messages) != 2 {
		t.Errorf("turning it off did not restore the agent: %v, %+v", a.advertised, a.messages)
	}
}

func TestPlanModeCanBeOnFromTheStart(t *testing.T) {
	equipped(t)
	opts := DefaultOptions()
	opts.PlanMode = true
	a := New(&fakeChatter{}, opts)
	if slices.Contains(a.advertised, tools.ToolApplyPatch) || !strings.Contains(a.messages[0].Content, planPrompt) {
		t.Errorf("advertised %v", a.advertised)
	}
}

func TestTheModelIsToldOnceThatPlanModeEnded(t *testing.T) {
	equipped(t)
	a := New(&fakeChatter{replies: []llm.Message{answer("a"), answer("b"), answer("c")}}, DefaultOptions())
	a.SetPlanMode(false) // it was never on, so there is nothing to say
	for _, prompt := range []string{"first", "second", "third"} {
		if prompt == "second" {
			a.SetPlanMode(true)
			a.SetPlanMode(false)
		}
		if _, err := a.Step(t.Context(), prompt); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	for _, m := range a.messages {
		if m.Role == "user" {
			got = append(got, m.Content)
		}
	}
	if want := []string{"first", planOverNote + "second", "third"}; !slices.Equal(got, want) {
		t.Errorf("requests = %q, want %q", got, want)
	}
}
