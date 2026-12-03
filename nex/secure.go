package nex

import (
	"fmt"

	nex "github.com/PretendoNetwork/nex-go/v2"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/Protarium-Network/wii-sports-club/database"
	"github.com/Protarium-Network/wii-sports-club/globals"
)

func StartSecureServer() {
	globals.SecureServer = nex.NewPRUDPServer()

	globals.SecureEndpoint = nex.NewPRUDPEndPoint(1)
	globals.SecureEndpoint.IsSecureEndPoint = true
	globals.SecureEndpoint.ServerAccount = globals.SecureServerAccount
	globals.SecureEndpoint.AccountDetailsByPID = globals.AccountDetailsByPID
	globals.SecureEndpoint.AccountDetailsByUsername = globals.AccountDetailsByUsername
	globals.SecureServer.BindPRUDPEndPoint(globals.SecureEndpoint)
	// globals.SecureServer.ByteStreamSettings.UseStructureHeader = true

	globals.SecureServer.LibraryVersions.SetDefault(nex.NewLibraryVersion(3, 4, 7))
	globals.SecureServer.AccessKey = globals.AccessKey

	globals.SecureEndpoint.OnData(func(packet nex.PacketInterface) {
		request := packet.RMCMessage()
		if request == nil {
			return
		}

		pid := uint64(packet.Sender().PID())
		fmt.Printf("[Secure] PID=%d %s\n", pid, DescribeMethod(request.ProtocolID, request.MethodID))
		if globals.Config.LogRMC && len(request.Parameters) > 0 {
			fmt.Printf("[Secure]   params (%d bytes): %x\n", len(request.Parameters), request.Parameters)
		}
	})

	globals.SecureEndpoint.OnError(func(err *nex.Error) {
		fmt.Printf("[Secure] ERROR 0x%08X %s\n", err.ResultCode, err.Message)
	})

	globals.MatchmakingManager = common_globals.NewMatchmakingManager(globals.SecureEndpoint, database.Postgres)

	registerCommonSecureServerProtocols()

	port := globals.Config.SecureServerPort

	globals.SecureServer.Listen(port)
}
