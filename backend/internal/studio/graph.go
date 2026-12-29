package studio

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Node struct {
	Combine *Combine `json:"combine,omitempty"`
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Step    *Step    `json:"step,omitempty"`
	X       float64  `json:"x"`
	Y       float64  `json:"y"`
}

type Edge struct {
	Source string `json:"source"`
	Target string `json:"target"`
	From   string `json:"from"`
	To     string `json:"to"`
}

type Graph struct {
	SecondarySlot string `json:"secondarySlot,omitempty"`
	Engine        string `json:"engine"`
	Slot          string `json:"slot"`
	Nodes         []Node `json:"nodes"`
	Edges         []Edge `json:"edges"`
}

var nodeID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func validLabel(s string) bool {
	return s != "" && strings.TrimSpace(s) == s && utf8.RuneCountInString(s) <= 100 && strings.IndexFunc(s, unicode.IsControl) < 0
}

// Single table ports have capacity one. Order comes exclusively from edges.
// Visiting every node from the unique source also excludes detached cycles.
func (g Graph) compile(columns []Column) (*Plan, error) {
	invalid := &CSVError{"invalid_graph", 0}
	if len(g.Nodes) < 3 || len(g.Nodes) > 18 || len(g.Edges) != len(g.Nodes)-1 || !validLabel(g.Slot) || g.SecondarySlot != "" {
		return nil, invalid
	}
	nodes := map[string]Node{}
	var start, end string
	for _, n := range g.Nodes {
		if n.Combine != nil || !nodeID.MatchString(n.ID) || nodes[n.ID].ID != "" || n.X < -10000 || n.X > 10000 || n.Y < -10000 || n.Y > 10000 || (n.Kind == "transform") != (n.Step != nil) {
			return nil, invalid
		}
		switch n.Kind {
		case "input":
			if start != "" {
				return nil, invalid
			}
			start = n.ID
		case "output":
			if end != "" {
				return nil, invalid
			}
			end = n.ID
		case "transform":
		default:
			return nil, invalid
		}
		nodes[n.ID] = n
	}
	if start == "" || end == "" {
		return nil, invalid
	}
	next := map[string]string{}
	incoming := map[string]bool{}
	for _, e := range g.Edges {
		if nodes[e.Source].ID == "" || nodes[e.Target].ID == "" || e.Source == end || e.Target == start ||
			e.From != "out" || e.To != "in" || incoming[e.Target] || next[e.Source] != "" {
			return nil, &CSVError{"incompatible_ports", 0}
		}
		next[e.Source] = e.Target
		incoming[e.Target] = true
	}
	plan := &Plan{Engine: g.Engine}
	for id := next[start]; id != end; id = next[id] {
		if nodes[id].Step == nil || len(plan.Steps) >= 16 {
			return nil, invalid
		}
		plan.Steps = append(plan.Steps, *nodes[id].Step)
	}
	if len(plan.Steps) != len(nodes)-2 {
		return nil, &CSVError{"cycle", 0}
	}
	if _, err := plan.compile(columns); err != nil {
		return nil, err
	}
	return plan, nil
}
