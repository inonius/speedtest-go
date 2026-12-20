package schema

import "time"

// SessionPort is a TCP connection used by a speedtest session.
type SessionPort struct {
	RecordedAt  time.Time
	SessionUUID string
	ClientIP    []byte
	ClientPort  int
	Endpoint    string
}
