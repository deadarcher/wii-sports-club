package main

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"strconv"
	"strings"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	"github.com/PretendoNetwork/plogger-go"
	"github.com/joho/godotenv"

	"github.com/Protarium-Network/wii-sports-club/database"
	"github.com/Protarium-Network/wii-sports-club/globals"
)

// defaultGameServerIDs are the NEX game server IDs Wii Sports Club is known to request tokens for.
// Override with PN_WSC_GAME_SERVER_IDS (comma separated) once confirmed per region.
var defaultGameServerIDs = []string{"1012F100", "10144E00"}

func requireEnv(name string) string {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		globals.Logger.Criticalf("%s environment variable not set", name)
		os.Exit(1)
	}

	return value
}

func requirePort(name string) int {
	value := requireEnv(name)
	port, err := strconv.Atoi(value)
	if err != nil || port < 0 || port > 65535 {
		globals.Logger.Criticalf("%s is not a valid port. Expected 0-65535, got %s", name, value)
		os.Exit(1)
	}

	return port
}

func init() {
	globals.Logger = plogger.NewLogger()

	if err := godotenv.Load(); err != nil {
		globals.Logger.Warning("No .env file loaded; using the process environment")
	}

	globals.Config.PostgresURI = requireEnv("PN_WSC_POSTGRES_URI")
	globals.Config.AuthenticationServerPort = requirePort("PN_WSC_AUTHENTICATION_SERVER_PORT")
	globals.Config.SecureServerHost = requireEnv("PN_WSC_SECURE_SERVER_HOST")
	globals.Config.SecureServerPort = requirePort("PN_WSC_SECURE_SERVER_PORT")
	globals.Config.AccountGRPCHost = requireEnv("PN_WSC_ACCOUNT_GRPC_HOST")
	globals.Config.AccountGRPCPort = uint16(requirePort("PN_WSC_ACCOUNT_GRPC_PORT"))
	globals.Config.AccountGRPCAPIKey = os.Getenv("PN_WSC_ACCOUNT_GRPC_API_KEY")
	globals.Config.LogRMC = strings.EqualFold(os.Getenv("PN_WSC_LOG_RMC"), "true")

	globals.Config.GameServerIDs = defaultGameServerIDs
	if ids := strings.TrimSpace(os.Getenv("PN_WSC_GAME_SERVER_IDS")); ids != "" {
		globals.Config.GameServerIDs = strings.Split(strings.ReplaceAll(ids, " ", ""), ",")
	}

	if globals.Config.AccountGRPCAPIKey == "" {
		globals.Logger.Warning("PN_WSC_ACCOUNT_GRPC_API_KEY not set; the account server will likely reject gRPC calls")
	}

	// * The Kerberos password only protects tickets between this process's own auth and secure
	// * servers, so a random one per run is fine (and is what Pretendo's servers do).
	globals.KerberosPassword = os.Getenv("PN_WSC_KERBEROS_PASSWORD")
	if globals.KerberosPassword == "" {
		buf := make([]byte, 16)
		if _, err := rand.Read(buf); err != nil {
			globals.Logger.Criticalf("Failed to generate Kerberos password: %v", err)
			os.Exit(1)
		}
		globals.KerberosPassword = hex.EncodeToString(buf)
	}

	globals.AuthenticationServerAccount = nex.NewAccount(types.NewPID(1), "Quazal Authentication", globals.KerberosPassword)
	globals.SecureServerAccount = nex.NewAccount(types.NewPID(2), "Quazal Rendez-Vous", globals.KerberosPassword)

	if err := globals.ConnectToAccountGRPC(globals.Config.AccountGRPCHost, globals.Config.AccountGRPCPort, globals.Config.AccountGRPCAPIKey); err != nil {
		globals.Logger.Criticalf("Failed to connect to account gRPC server: %v", err)
		os.Exit(1)
	}

	database.ConnectPostgres()
}
