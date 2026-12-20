package libbox

import (
	"github.com/sagernet/sing-box/daemon"
)

// newLogEntry leaves the fields of SPEC 192 zero for a line of an older core.
func newLogEntry(message *daemon.Log_Message) LogEntry {
	return LogEntry{
		Level:                    int32(message.Level),
		Message:                  message.Message,
		TimeUnixMilli:            message.TimeUnixMilli,
		Tag:                      message.Tag,
		ConnectionID:             int64(message.ConnectionID),
		ConnectionStartUnixMilli: message.ConnectionStartUnixMilli,
		SinceStartMilli:          message.SinceStartMilli,
	}
}
