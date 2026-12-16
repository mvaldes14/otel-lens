package config

import "go.yaml.in/yaml/v3"

func (d *Document) project() error {
	return fields(d.root, func(key string, value *yaml.Node) error {
		var ids *[]string
		switch key {
		case "receivers":
			ids = &d.Receivers
		case "processors":
			ids = &d.Processors
		case "exporters":
			ids = &d.Exporters
		case "connectors":
			ids = &d.Connectors
		case "extensions":
			ids = &d.Extensions
		case "service":
			return fields(value, d.projectService)
		default:
			return nil
		}
		return fields(value, func(id string, settings *yaml.Node) error {
			if id == "" || (!opaque(settings) && settings.Kind != yaml.MappingNode && settings.Tag != "!!null") {
				return errShape
			}
			*ids = append(*ids, id)
			return nil
		})
	})
}

func (d *Document) projectService(key string, value *yaml.Node) error {
	switch key {
	case "extensions":
		return references(value, &d.ServiceExtensions)
	case "pipelines":
		return fields(value, func(id string, settings *yaml.Node) error {
			if id == "" {
				return errShape
			}
			p := Pipeline{ID: id}
			err := fields(settings, func(key string, value *yaml.Node) error {
				switch key {
				case "receivers":
					return references(value, &p.Receivers)
				case "processors":
					return references(value, &p.Processors)
				case "exporters":
					return references(value, &p.Exporters)
				default:
					return nil
				}
			})
			if err != nil {
				return err
			}
			d.Pipelines = append(d.Pipelines, p)
			return nil
		})
	default:
		return nil
	}
}

func fields(n *yaml.Node, visit func(string, *yaml.Node) error) error {
	if opaque(n) {
		return nil
	}
	if n.Kind != yaml.MappingNode {
		return errShape
	}
	for i := 0; i < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if isInclude(k) || unresolved(k) != "" {
			continue
		}
		if err := visit(k.Value, v); err != nil {
			return err
		}
	}
	return nil
}

func references(n *yaml.Node, refs *[]string) error {
	if opaque(n) {
		return nil
	}
	if n.Kind != yaml.SequenceNode {
		return errShape
	}
	*refs = make([]string, len(n.Content))
	for i, item := range n.Content {
		if opaque(item) {
			continue
		}
		if item.Kind != yaml.ScalarNode || item.Tag != "!!str" || item.Value == "" {
			return errShape
		}
		(*refs)[i] = item.Value
	}
	return nil
}
