// Package agentkit is a small, dependency-free base for "talk to the AI and let
// it use tools" in a chat bot, in the spirit of MCP but in-process.
//
//   - Tool / Registry: functions the AI may call (place_order, check_stock...),
//     each with a typed parameter list that is validated BEFORE it runs.
//   - Router: rules that decide, per message, whether the normal flow or the
//     agent handles it (by bot LID, by sender, by keyword).
//   - Agent: the loop (AI -> tool -> AI -> reply) with hard limits, optional
//     knowledge, per-chat memory and a confirm step for risky tools.
//
// Rules it keeps (same as the rest of the project): AI never blocks a reply
// (any AI failure returns a fixed fallback), AI only chooses words and tools,
// plain code validates and runs them, and risky tools need a "yes" first.
package agentkit

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type ParamType string

const (
	String  ParamType = "string"
	Number  ParamType = "number"
	Integer ParamType = "integer"
	Boolean ParamType = "boolean"
	Enum    ParamType = "enum"
)

// Param describes one argument of a tool.
type Param struct {
	Name        string
	Type        ParamType
	Description string
	Required    bool
	Enum        []string // for Type == Enum
}

// Call is one tool invocation asked for by the AI.
type Call struct {
	Tool   string
	Args   map[string]any
	ChatID string            // who is talking; set by the Agent
	Meta   map[string]string // tenant id, device lid... set by the caller
}

// Tool is one thing the AI can do.
type Tool struct {
	Name        string
	Description string
	Params      []Param
	// Confirm: the user must say yes before Run is called (orders, payments, deletes).
	Confirm bool
	// Summary describes a pending call to the user ("Order 2 x Shirt, total ...?").
	// Optional; the default lists the arguments.
	Summary func(Call) string
	Run     func(ctx context.Context, c Call) (string, error)
}

// Registry holds the tools of one agent.
type Registry struct{ tools map[string]Tool }

func NewRegistry() *Registry { return &Registry{tools: map[string]Tool{}} }

// Register adds a tool. It panics on a programming mistake (empty or duplicate name).
func (r *Registry) Register(t Tool) {
	if strings.TrimSpace(t.Name) == "" || t.Run == nil {
		panic("agentkit: tool needs a name and a Run function")
	}
	if _, dup := r.tools[t.Name]; dup {
		panic("agentkit: duplicate tool " + t.Name)
	}
	r.tools[t.Name] = t
}

func (r *Registry) Get(name string) (Tool, bool) { t, ok := r.tools[name]; return t, ok }

// Names returns the tool names, sorted.
func (r *Registry) Names() []string {
	out := make([]string, 0, len(r.tools))
	for n := range r.tools {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Describe renders the tool list for the prompt.
func (r *Registry) Describe() string {
	var b strings.Builder
	for _, n := range r.Names() {
		t := r.tools[n]
		fmt.Fprintf(&b, "- %s: %s\n", t.Name, t.Description)
		for _, p := range t.Params {
			req := "optional"
			if p.Required {
				req = "required"
			}
			extra := ""
			if p.Type == Enum {
				extra = " one of " + strings.Join(p.Enum, "|")
			}
			fmt.Fprintf(&b, "    * %s (%s%s, %s): %s\n", p.Name, p.Type, extra, req, p.Description)
		}
	}
	return b.String()
}

// Validate checks the call against the tool's parameter list and returns the
// cleaned arguments (numbers coerced, unknown arguments dropped). The AI never
// gets to run a tool with arguments that do not fit.
func (r *Registry) Validate(c Call) (Tool, map[string]any, error) {
	t, ok := r.tools[c.Tool]
	if !ok {
		return Tool{}, nil, fmt.Errorf("unknown tool %q", c.Tool)
	}
	clean := map[string]any{}
	for _, p := range t.Params {
		v, present := c.Args[p.Name]
		if !present || v == nil || (p.Type == String && strings.TrimSpace(fmt.Sprint(v)) == "") {
			if p.Required {
				return t, nil, fmt.Errorf("missing required argument %q", p.Name)
			}
			continue
		}
		cv, err := coerce(p, v)
		if err != nil {
			return t, nil, fmt.Errorf("argument %q: %v", p.Name, err)
		}
		clean[p.Name] = cv
	}
	return t, clean, nil
}

func coerce(p Param, v any) (any, error) {
	switch p.Type {
	case String:
		return strings.TrimSpace(fmt.Sprint(v)), nil
	case Number, Integer:
		var f float64
		switch x := v.(type) {
		case float64:
			f = x
		case int:
			f = float64(x)
		case string:
			g, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
			if err != nil {
				return nil, fmt.Errorf("%q is not a number", x)
			}
			f = g
		default:
			return nil, fmt.Errorf("not a number")
		}
		if p.Type == Integer {
			if f != float64(int64(f)) {
				return nil, fmt.Errorf("must be a whole number")
			}
			return int(f), nil
		}
		return f, nil
	case Boolean:
		switch x := v.(type) {
		case bool:
			return x, nil
		case string:
			switch strings.ToLower(strings.TrimSpace(x)) {
			case "true", "yes":
				return true, nil
			case "false", "no":
				return false, nil
			}
		}
		return nil, fmt.Errorf("not true/false")
	case Enum:
		s := strings.TrimSpace(fmt.Sprint(v))
		for _, e := range p.Enum {
			if strings.EqualFold(e, s) {
				return e, nil
			}
		}
		return nil, fmt.Errorf("%q is not one of %s", s, strings.Join(p.Enum, ", "))
	}
	return nil, fmt.Errorf("unsupported type %q", p.Type)
}
