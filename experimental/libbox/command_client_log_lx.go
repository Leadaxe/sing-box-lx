package libbox

import (
	"github.com/sagernet/sing-box/daemon"
)

func (c *CommandClient) logRequest() *daemon.SubscribeLogRequest {
	return &daemon.SubscribeLogRequest{Structured: c.options.StructuredLog}
}

// newLogEntry leaves the fields of SPEC 192 zero for a line that came as one string.
func newLogEntry(message *daemon.Log_Message) *LogEntry {
	return &LogEntry{
		Level:                    int32(message.Level),
		Message:                  message.Message,
		TimeUnixMilli:            message.TimeUnixMilli,
		Tag:                      message.Tag,
		ConnectionID:             int64(message.ConnectionID),
		ConnectionStartUnixMilli: message.ConnectionStartUnixMilli,
		SinceStartMilli:          message.SinceStartMilli,
	}
}
