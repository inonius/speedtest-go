package schema

// SessionInfo is what v3backend knows about a test, for one IP version
type SessionInfo struct {
	// packet loss rates (%). nil: not available
	DownloadLoss *float64
	UploadLoss   *float64
	// "AS64496 Example Network". empty: not available
	ISP string
}
