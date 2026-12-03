package globals

// ServerConfig holds the runtime configuration, read from PN_WSC_* environment variables in init.go.
type ServerConfig struct {
	PostgresURI              string
	AuthenticationServerPort int
	SecureServerHost         string
	SecureServerPort         int
	AccountGRPCHost          string
	AccountGRPCPort          uint16
	AccountGRPCAPIKey        string
	// GameServerIDs are the NEX game server IDs (hex, as registered on the account server)
	// whose tokens this server accepts.
	GameServerIDs []string
	// LogRMC prints every RMC call received, for protocol bring-up and debugging.
	LogRMC bool
}

// Config is populated during init.
var Config ServerConfig

// AccessKey is Wii Sports Club's NEX access key.
const AccessKey = "4d324052"
