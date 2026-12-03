package secureconnection

import (
	"github.com/PretendoNetwork/nex-go/v2"
	secure_connection "github.com/PretendoNetwork/nex-protocols-go/v2/secure-connection"

	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
)

// testConnectivity answers SecureConnection::TestConnectivity (method 5), which takes no parameters and
// returns nothing. A real Wii U calls it when a peer stops answering during a Wii Sports Club match, to check
// whether its own connection to the server still works; an error reply makes it give up the match
// (seen 2026-11-24 with a real console against an emulated opponent).
func (commonProtocol *CommonProtocol) testConnectivity(err error, packet nex.PacketInterface, callID uint32) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Critical(err.Error())
		return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, "change_error")
	}

	rmcResponse := nex.NewRMCSuccess(packet.Sender().Endpoint(), nil)
	rmcResponse.ProtocolID = secure_connection.ProtocolID
	rmcResponse.MethodID = secure_connection.MethodTestConnectivity
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
