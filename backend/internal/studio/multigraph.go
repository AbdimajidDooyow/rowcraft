package studio

import "context"

const multiEngine = "multi-v1"

func isInput(kind string) bool { return kind == "input" || kind == "secondary" }

type graphStage struct {
	id, left, right string
	step            *Step
	combine         *combination
}

func (g Graph) compileMulti(primary, secondary []Column) ([]graphStage, error) {
	invalid := &CSVError{"invalid_graph", 0}
	ports := &CSVError{"incompatible_ports", 0}
	if g.Engine != multiEngine || !validLabel(g.Slot) || !validLabel(g.SecondarySlot) || g.Slot == g.SecondarySlot ||
		len(g.Nodes) < 4 || len(g.Nodes) > 19 || len(g.Edges) != len(g.Nodes)-1 {
		return nil, invalid
	}
	nodes := make(map[string]Node, len(g.Nodes))
	types := map[string]string{}
	for _, n := range g.Nodes {
		if !nodeID.MatchString(n.ID) || nodes[n.ID].ID != "" || n.X < -10000 || n.X > 10000 || n.Y < -10000 || n.Y > 10000 ||
			(n.Kind == "transform") != (n.Step != nil) || (n.Kind == "combine") != (n.Combine != nil) {
			return nil, invalid
		}
		switch n.Kind {
		case "input", "secondary", "output", "combine":
			if types[n.Kind] != "" {
				return nil, invalid
			}
			types[n.Kind] = n.ID
		case "transform":
		default:
			return nil, invalid
		}
		nodes[n.ID] = n
	}
	if len(types) != 4 {
		return nil, invalid
	}

	inputs := map[string]map[string]string{}
	used := map[string]bool{}
	for _, e := range g.Edges {
		from, to := nodes[e.Source], nodes[e.Target]
		if from.ID == "" || to.ID == "" || from.Kind == "output" || isInput(to.Kind) || used[from.ID] || e.From != "out" ||
			(e.To != "in" && (e.To != "right" || to.Kind != "combine")) {
			return nil, ports
		}
		if inputs[to.ID] == nil {
			inputs[to.ID] = map[string]string{}
		}
		if inputs[to.ID][e.To] != "" {
			return nil, ports
		}
		inputs[to.ID][e.To] = from.ID
		used[from.ID] = true
	}
	if len(inputs[types["combine"]]) != 2 {
		return nil, ports
	}

	var stages []graphStage
	visited := map[string]bool{}
	var visit func(string) ([]Column, error)
	visit = func(id string) ([]Column, error) {
		if id == "" {
			return nil, ports
		}
		if visited[id] {
			return nil, &CSVError{"cycle", 0}
		}
		visited[id] = true
		n := nodes[id]
		switch n.Kind {
		case "input":
			return primary, nil
		case "secondary":
			return secondary, nil
		}
		stage := graphStage{id: id, left: inputs[id]["in"]}
		left, err := visit(stage.left)
		if err != nil {
			return nil, err
		}
		switch n.Kind {
		case "combine":
			stage.right = inputs[id]["right"]
			right, err := visit(stage.right)
			if err != nil {
				return nil, err
			}
			op, err := n.Combine.compile(left, right)
			if err != nil {
				return nil, err
			}
			stage.combine, left = &op, op.columns
		case "transform":
			op, ok := n.Step.compile(left)
			if !ok {
				return nil, &CSVError{"invalid_step", len(stages) + 1}
			}
			stage.step, left = n.Step, op.schema
		}
		stages = append(stages, stage)
		return left, nil
	}
	if _, err := visit(types["output"]); err != nil {
		return nil, err
	}
	if len(visited) != len(nodes) {
		return nil, &CSVError{"cycle", 0}
	}
	return stages, nil
}

func (g Graph) ExecuteMulti(ctx context.Context, primary, secondary *CSV, engine string, mb int, report func(int), enter func(int) error) (*Output, error) {
	stages, err := g.compileMulti(primary.Columns, secondary.Columns)
	if err != nil {
		return nil, ErrIntegrity
	}
	tables := map[string]*CSV{}
	for _, n := range g.Nodes {
		switch n.Kind {
		case "input":
			tables[n.ID] = primary
		case "secondary":
			tables[n.ID] = secondary
		}
	}
	var counts []Counts
	var diff *DiffCounts
	var result *CSV
	for i, stage := range stages {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := enter(i + 1); err != nil {
			return nil, err
		}
		left := tables[stage.left]
		switch {
		case stage.step != nil:
			var stepCounts []Counts
			result, stepCounts, err = left.transform(ctx, Plan{Engine: "clean-v1", Steps: []Step{*stage.step}}, left.Count, nil)
			counts = append(counts, stepCounts...)
		case stage.combine != nil:
			right := tables[stage.right]
			result, diff, err = stage.combine.evaluate(ctx, left, right)
			if err == nil {
				counts = append(counts, Counts{Input: left.Count + right.Count, Kept: result.Count})
			}
			delete(tables, stage.right)
		default:
			result = left
		}
		if err != nil {
			return nil, err
		}
		delete(tables, stage.left)
		tables[stage.id] = result
		report(70 * (i + 1) / len(stages))
	}
	out, err := stageOutput(ctx, result, counts, engine, mb, report)
	if err == nil {
		out.Diff = diff
	}
	return out, err
}
