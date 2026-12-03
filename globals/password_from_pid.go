package globals

import (
	"context"

	pb "github.com/PretendoNetwork/grpc/go/account/v2"
	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	"google.golang.org/grpc/metadata"
)

// PasswordFromPID fetches the NEX password for a PID from the account server.
func PasswordFromPID(pid types.PID) (string, uint32) {
	ctx := metadata.NewOutgoingContext(context.Background(), GRPCAccountCommonMetadata)

	response, err := GRPCAccountClient.GetNEXPassword(ctx, &pb.GetNEXPasswordRequest{Pid: uint32(pid)})
	if err != nil {
		Logger.Errorf("GetNEXPassword failed for PID %d: %v", pid, err)
		return "", nex.ResultCodes.RendezVous.InvalidUsername
	}

	return response.Password, 0
}
