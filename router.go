package agentkit

import (
	"encoding/json"
	"sort"
	"strings"
)

// Mode says who handles a message.
type Mode string

const (
	ModeFlow  Mode = "flow"  // the normal campaign/step flow
	ModeAgent Mode = "agent" // the AI agent with tools
	ModeSkip  Mode = "skip"  // do not answer (e.g. the owner's own chats)
)

// Message is what the router looks at.
type Message struct {
	DeviceLID string // the bot account that received it
	ChatJID   string // the customer's chat id / phone
	Text      string
}

// Rule: when every non-empty condition matches, use Mode (and Target).
// Within one list it is "any of"; between lists it is "and".
type Rule struct {
	ID       string   `json:"id"`
	Priority int      `json:"priority"` // lower number is checked first
	Enabled  *bool    `json:"enabled,omitempty"`
	Devices  []string `json:"devices,omitempty"`  // bot LIDs
	Senders  []string `json:"senders,omitempty"`  // chat ids / phones; a trailing * is a prefix match
	Keywords []string `json:"keywords,omitempty"` // any word in the message (case-insensitive)
	Mode     Mode     `json:"mode"`
	Target   string   `json:"target,omitempty"` // campaign id for flow, agent name for agent
}

// Decision is the router's answer.
type Decision struct {
	Mode   Mode
	Target string
	RuleID string // "" when the default was used
}

// Router picks the handler for a message. The default is the normal flow, so
// installing the agent can never take over chats that no rule names.
type Router struct {
	rules   []Rule
	Default Decision
}

func NewRouter(rules ...Rule) *Router {
	r := &Router{Default: Decision{Mode: ModeFlow}}
	r.SetRules(rules)
	return r
}

// ParseRules reads rules from JSON (for a settings column or a file).
func ParseRules(data []byte) ([]Rule, error) {
	var rs []Rule
	return rs, json.Unmarshal(data, &rs)
}

func (r *Router) SetRules(rules []Rule) {
	cp := make([]Rule, len(rules))
	copy(cp, rules)
	sort.SliceStable(cp, func(i, j int) bool { return cp[i].Priority < cp[j].Priority })
	r.rules = cp
}

func (r *Router) Route(m Message) Decision {
	for _, rule := range r.rules {
		if rule.Enabled != nil && !*rule.Enabled {
			continue
		}
		if rule.Mode == "" || !matches(rule, m) {
			continue
		}
		return Decision{Mode: rule.Mode, Target: rule.Target, RuleID: rule.ID}
	}
	return r.Default
}

func matches(r Rule, m Message) bool {
	if len(r.Devices) == 0 && len(r.Senders) == 0 && len(r.Keywords) == 0 {
		return false // an empty rule must not capture everything by accident
	}
	if len(r.Devices) > 0 && !anyID(r.Devices, m.DeviceLID) {
		return false
	}
	if len(r.Senders) > 0 && !anyID(r.Senders, m.ChatJID) {
		return false
	}
	if len(r.Keywords) > 0 {
		low := strings.ToLower(m.Text)
		hit := false
		for _, k := range r.Keywords {
			if k = strings.ToLower(strings.TrimSpace(k)); k != "" && strings.Contains(low, k) {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	return true
}

func anyID(list []string, id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}
	for _, p := range list {
		p = strings.TrimSpace(p)
		if strings.HasSuffix(p, "*") {
			if strings.HasPrefix(id, strings.TrimSuffix(p, "*")) {
				return true
			}
		} else if p == id {
			return true
		}
	}
	return false
}
