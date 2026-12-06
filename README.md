# agentkit

A small base (standard library only) for: **a chat message comes in, a rule decides who handles it (the normal flow or an AI agent), and the agent can use tools** (check stock, place an order...). It works like MCP tools, but inside your Go program: no server, no protocol.

```
message ──► Router (rules) ──┬─► flow      (your campaign/steps, unchanged)
                             ├─► agent     (AI + tools + optional knowledge)
                             └─► skip      (do not answer)
```

## The three parts

| Part | What it does |
|---|---|
| `Router` | Rules by bot LID, by sender, by keyword. First match by priority wins. **No match = normal flow**, so the agent never takes over chats you did not name. An empty rule matches nothing. |
| `Registry` / `Tool` | Functions the AI may call. Every call is checked against the typed parameter list first (missing, wrong type, unknown tool, unknown arguments dropped). |
| `Agent` | The loop: model → (tool → model)* → reply. Max 4 model calls, 9 s each. Memory per chat. Optional `Knowledge`. |

## Safety rules built in
1. **AI never blocks a reply.** Model down, slow, empty, broken JSON, or too many steps: the customer gets a fixed fallback and `Escalate=true` (label the chat "needs human").
2. **AI only picks words and tools.** Plain code validates arguments and runs tools.
3. **Risky tools need YES.** A tool with `Confirm: true` (orders, payments) is never run by the model. The customer sees a summary, and only a plain-code "yes" runs it. "No" cancels. Any other message drops it, so an old "yes" can never place an order later. Pending is per chat.
4. **Tool results are labelled as data** in the prompt, so text inside them is not treated as instructions.
5. **Knowledge is optional.** No `Knowledge` = no knowledge section in the prompt.

## Use it
```go
reg := agentkit.NewRegistry()
reg.Register(agentkit.PlaceOrderTool(myStore)) // myStore: CreateOrder(ctx, Order) (id, error)  <- your DB
reg.Register(myStockTool)

agent := &agentkit.Agent{LLM: myLLM, Tools: reg, Knowledge: myKB, System: "You are the sales assistant of ..."}

router := agentkit.NewRouter(
    agentkit.Rule{ID: "sales-line", Priority: 1, Devices: []string{"<bot lid>"}, Mode: agentkit.ModeAgent, Target: "sales"},
    agentkit.Rule{ID: "me", Priority: 0, Senders: []string{"2547000000*"}, Mode: agentkit.ModeSkip},
)

d := router.Route(agentkit.Message{DeviceLID: lid, ChatJID: chat, Text: text})
if d.Mode == agentkit.ModeAgent {
    out := agent.Handle(ctx, agentkit.Input{ChatID: chat, Text: text})
    send(out.Reply)            // always non-empty
    if out.Escalate { label(chat, "needs human") }
}
```
`LLM` is one method: `Complete(ctx, prompt) (string, error)`. `Knowledge` is one method: `Search(ctx, q, k) ([]string, error)`. Wrap `knowledgekit` (PDF/FAQ) or a product search.

Rules can be stored as JSON (`ParseRules`), e.g. in a settings column.

## Adding your own tool (pattern)
Give it a name, a description the AI can read, typed `Params`, `Confirm: true` if it changes anything, and a `Run` that does the real work (DB call). Look at `orders.go`.

## Automated tests (`go test -race ./...`, all with a fake model)
Argument checking (types, enums, bools, unknown arguments dropped, missing required) · router (priority, disabled rule, wildcard sender, device, keyword AND, empty rule, default flow, JSON rules) · plain reply · plain-text answer accepted, broken JSON never sent to the customer · tool then reply, result fed back · invalid tool call not run · step cap · AI down / nil / empty = fallback · slow model times out · order needs YES, "no" cancels, moving on drops it, per-chat pending, store failure · knowledge used / absent · memory cap · tool output labelled as data.

More checks to run by hand once wired into a bot are in [TESTING.md](TESTING.md). MIT license.
