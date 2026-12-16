package config

import "go.yaml.in/yaml/v3"

// SendingQueueSetting records the literal flag or the reason it could not be
// read. It never represents Collector defaults or observed runtime state.
type SendingQueueSetting uint8

const (
	QueueOmitted SendingQueueSetting = iota
	QueueDisabled
	QueueEnabled
	QueueMalformed
	QueueUnresolved
)

func projectSendingQueue(settings *yaml.Node, unresolved bool) SendingQueueSetting {
	if unresolved {
		return QueueUnresolved
	}
	queue := literalField(settings, "sending_queue")
	if queue == nil {
		return QueueOmitted
	}
	if queue.Kind != yaml.MappingNode {
		return QueueMalformed
	}
	switch literalBool(literalField(queue, "enabled")) {
	case BoolFalse:
		return QueueDisabled
	case BoolTrue:
		return QueueEnabled
	case BoolOmitted:
		return QueueOmitted
	default:
		return QueueMalformed
	}
}
