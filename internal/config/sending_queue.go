package config

import "go.yaml.in/yaml/v3"

func projectSendingQueueEnabled(settings *yaml.Node, unresolved bool) LiteralBool {
	if unresolved {
		return BoolUnknown
	}
	queue := literalField(settings, "sending_queue")
	if queue == nil {
		return BoolOmitted
	}
	if queue.Kind != yaml.MappingNode || opaque(queue) {
		return BoolUnknown
	}
	return literalBool(literalField(queue, "enabled"))
}
