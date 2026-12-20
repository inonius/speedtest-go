package schema

// SessionInfo is what v3backend knows about a test, for one IP version
type SessionInfo struct {
	// packet loss rates (%). nil: not available
	DownloadLoss *float64
	UploadLoss   *float64
	// nil: not available
	Hops *int
	// "AS64496 Example Network". empty: not available
	ISP string
	// telemetry IDs of the IPv4 and IPv6 tests of the session. empty: not tested or not finished
	IPv4ID, IPv6ID string
}
