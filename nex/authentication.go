package nex

import (
	"fmt"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/Protarium-Network/wii-sports-club/globals"
)

var serverBuildString string

func StartAuthenticationServer() {
	globals.AuthenticationServer = nex.NewPRUDPServer()

	globals.AuthenticationEndpoint = nex.NewPRUDPEndPoint(1)
	globals.AuthenticationEndpoint.ServerAccount = globals.AuthenticationServerAccount
	globals.AuthenticationEndpoint.AccountDetailsByPID = globals.AccountDetailsByPID
	globals.AuthenticationEndpoint.AccountDetailsByUsername = globals.AccountDetailsByUsername
	globals.AuthenticationServer.BindPRUDPEndPoint(globals.AuthenticationEndpoint)
	// globals.AuthenticationServer.ByteStreamSettings.UseStructureHeader = true

	globals.AuthenticationServer.LibraryVersions.SetDefault(nex.NewLibraryVersion(3, 4, 7))
	globals.AuthenticationServer.AccessKey = globals.AccessKey

	globals.AuthenticationEndpoint.OnData(func(packet nex.PacketInterface) {
		request := packet.RMCMessage()
		if request == nil {
			return
		}

		pid := uint64(packet.Sender().PID())
		fmt.Printf("[Auth] PID=%d %s\n", pid, DescribeMethod(request.ProtocolID, request.MethodID))
		if globals.Config.LogRMC && len(request.Parameters) > 0 {
			fmt.Printf("[Auth]   params (%d bytes): %x\n", len(request.Parameters), request.Parameters)
		}
	})

	globals.AuthenticationEndpoint.OnError(func(err *nex.Error) {
		fmt.Printf("[Auth] ERROR 0x%08X %s\n", err.ResultCode, err.Message)
	})

	registerCommonAuthenticationServerProtocols()

	port := globals.Config.AuthenticationServerPort

	globals.AuthenticationServer.Listen(port)
}
