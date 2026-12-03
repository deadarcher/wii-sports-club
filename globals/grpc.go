package globals

import (
	"fmt"

	pb "github.com/PretendoNetwork/grpc/go/account/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

// ConnectToAccountGRPC connects to the Pretendo account server's gRPC service (v2).
// It is used to look up NEX passwords and to exchange NEX tokens for user data.
func ConnectToAccountGRPC(host string, port uint16, apiKey string) error {
	conn, err := grpc.NewClient(fmt.Sprintf("%s:%d", host, port), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}

	GRPCAccountClientConnection = conn
	GRPCAccountClient = pb.NewAccountServiceClient(conn)
	GRPCAccountCommonMetadata = metadata.Pairs("X-API-Key", apiKey)

	return nil
}
