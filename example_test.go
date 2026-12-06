package agentkit_test

import (
	"context"
	"fmt"

	"github.com/mrmhthegreat/agentkit"
)

// scriptedLLM stands in for a real model: first it asks for a tool, then it replies.
type scriptedLLM struct{ calls int }

func (m *scriptedLLM) Complete(_ context.Context, _ string) (string, error) {
	m.calls++
	if m.calls == 1 {
		return `{"tool":"stock","args":{"item":"shirt"}}`, nil
	}
	return `{"reply":"Yes, we have 12 shirts in stock."}`, nil
}

func Example() {
	reg := agentkit.NewRegistry()
	reg.Register(agentkit.Tool{
		Name:        "stock",
		Description: "How many of an item are in stock",
		Params:      []agentkit.Param{{Name: "item", Type: agentkit.String, Required: true}},
		Run: func(_ context.Context, c agentkit.Call) (string, error) {
			return "12 in stock", nil // your database call goes here
		},
	})
	agent := &agentkit.Agent{LLM: &scriptedLLM{}, Tools: reg, System: "You are the sales assistant of a shop."}

	router := agentkit.NewRouter(
		agentkit.Rule{ID: "me", Priority: 0, Senders: []string{"2547000000*"}, Mode: agentkit.ModeSkip},
		agentkit.Rule{ID: "sales-line", Priority: 1, Devices: []string{"sales-bot"}, Mode: agentkit.ModeAgent},
	)

	d := router.Route(agentkit.Message{DeviceLID: "sales-bot", ChatJID: "2541111", Text: "do you have shirts?"})
	fmt.Println(d.Mode)
	out := agent.Handle(context.Background(), agentkit.Input{ChatID: "2541111", Text: "do you have shirts?"})
	fmt.Println(out.Reply)

	other := router.Route(agentkit.Message{DeviceLID: "other-bot", ChatJID: "2541111", Text: "hi"})
	fmt.Println(other.Mode) // no rule matched: your normal flow keeps the chat
	// Output:
	// agent
	// Yes, we have 12 shirts in stock.
	// flow
}
