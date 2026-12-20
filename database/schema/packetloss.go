package schema

// PacketLoss is the packet loss rates (%) of a test. nil: not available
type PacketLoss struct {
	Download *float64
	Upload   *float64
}
