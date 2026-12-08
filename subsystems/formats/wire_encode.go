package formats

import (
	"encoding/json"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

func diagramToWire(graph diagrams.Diagram, children bool) diagramWire {
	props := propertiesByKey(graph.StoredProperties())
	custom, extra := splitProperties(props, "id", "dialect", "direction")
	return newDiagramWire(graph.Ref().ID(), graph.Dialect(), string(graph.Direction()),
		levelToWire(graph.Root(), children), classesToWire(graph.Classes()), custom, extra)
}

func classesToWire(styles []values.Definition) map[string]classWire {
	classes := make(map[string]classWire, len(styles))
	for _, definition := range styles {
		id := definition.Ref().ID()
		classes[id] = classFromProperties(id, propertiesByKey(definition.Properties()))
	}
	return classes
}

func levelToWire(level diagrams.Level, children bool) levelWire {
	props := propertiesByKey(level.StoredProperties())
	_, extra := splitProperties(props, "id", "direction", "order")
	wire := newWireLevel(level.Ref().ID(), textValue(props, "direction"), extra)
	for _, node := range level.Nodes() {
		id := node.Ref().ID()
		wire.addNode(id, nodeToWire(node, children))
	}
	for _, edge := range level.Edges() {
		wire.addEdge(edgeToWire(edge))
	}
	for _, group := range level.Groups() {
		wire.addGroup(groupToWire(group))
	}
	return wire
}

func nodeToWire(entity diagrams.Entity, children bool) nodeWire {
	props := propertiesByKey(entity.StoredProperties())
	custom, extra := splitProperties(props, "id", "label", "shape", "class", "childLink")
	var child *levelWire
	if children {
		if level, ok := entity.ChildLevel(); ok {
			wire := levelToWire(level, true)
			child = &wire
		}
	}
	return newNodeWire(entity.Ref().ID(), entity.Label(), textValue(props, "shape"),
		entity.Class(), entity.ChildLink(), custom, child, extra)
}

func edgeToWire(entity diagrams.Entity) edgeWire {
	props := propertiesByKey(entity.StoredProperties())
	custom, extra := splitProperties(props, "id", "from", "to", "label", "kind")
	return newEdgeWire(entity.Ref().ID(), entity.FromID(), entity.ToID(), entity.Label(), textValue(props, "kind"), custom, extra)
}

func groupToWire(entity diagrams.Entity) groupWire {
	props := propertiesByKey(entity.StoredProperties())
	custom, extra := splitProperties(props, "id", "label", "nodeIDs", "direction")
	return newGroupWire(entity.Ref().ID(), entity.Label(), entity.Members(), textValue(props, "direction"), custom, extra)
}

func encodeOMMD(wire diagramWire) ([]byte, error) {
	data, err := json.MarshalIndent(wire, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
