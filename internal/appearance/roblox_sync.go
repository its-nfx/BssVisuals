package appearance

const (
	SyncNotDetected   = "not_detected"
	SyncReady         = "ready"
	SyncDetecting     = "detecting"
	SyncWaiting       = "waiting_bss"
	SyncConnecting    = "connecting"
	SyncActive        = "synced"
	SyncDisconnecting = "disconnecting"
)

// RobloxSyncState — состояние игрового подключения, для Gio.
type RobloxSyncState struct {
	AutoSync bool   `json:"autoSync"`
	Status   string `json:"status"`
	Started  int64  `json:"started"`
	Message  string `json:"message,omitempty"`
}

func (s RobloxSyncState) Enabled() bool { return s.Status == SyncConnecting || s.Status == SyncActive }
func (s RobloxSyncState) ToggleAvailable() bool {
	return s.Status == SyncReady || s.Status == SyncDetecting || s.Status == SyncWaiting || s.Enabled()
}
