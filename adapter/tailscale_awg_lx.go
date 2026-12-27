package adapter

// TailscaleTransportStatus describes local configuration and application only.
type TailscaleTransportStatus struct {
	ConfiguredMode     string
	AppliedMode        string
	ProfileID          string
	ProfileFingerprint string
	Applied            bool
	LastError          string
}
