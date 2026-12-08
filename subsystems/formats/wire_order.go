package formats

import (
	"maps"
	"slices"
)

func (g levelWire) nodeIDs() []string {
	seen := make(map[string]bool, len(g.nodes))
	out := make([]string, 0, len(g.nodes))
	for _, id := range g.order {
		if _, ok := g.nodes[id]; ok && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(g.nodes)) {
		if !seen[id] {
			out = append(out, id)
		}
	}
	return out
}

func mergeClasses(base, extra map[string]classWire) {
	for k, v := range extra {
		if _, exists := base[k]; !exists {
			base[k] = v
		}
	}
}
