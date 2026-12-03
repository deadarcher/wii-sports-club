package globals

import (
	"context"
	"fmt"
	"time"

	pb "github.com/PretendoNetwork/grpc/go/account/v2"
	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	account_management_types "github.com/PretendoNetwork/nex-protocols-go/v2/account-management/types"
	ticket_granting_types "github.com/PretendoNetwork/nex-protocols-go/v2/ticket-granting/types"
	"google.golang.org/grpc/metadata"
)

// ValidateLoginData checks the NEX token a console presents at login by exchanging it with the
// account server (ExchangeNEXTokenForUserData). This mirrors ValidatePNLoginData from
// nex-protocols-common-go v2.6, which the vendored common library used here predates.
func ValidateLoginData(pid types.PID, loginData types.DataHolder) *nex.Error {
	var token string

	loginDataType := loginData.Object.DataObjectID().(types.String)

	switch loginDataType {
	case "NintendoLoginData": // * Wii U
		token = string(loginData.Object.Copy().(ticket_granting_types.NintendoLoginData).Token)
	case "AccountExtraInfo": // * 3DS
		token = string(loginData.Object.Copy().(account_management_types.AccountExtraInfo).NEXToken)
	case "AuthenticationInfo": // * 3DS / Wii U
		token = string(loginData.Object.Copy().(ticket_granting_types.AuthenticationInfo).Token)
	default:
		return nex.NewError(nex.ResultCodes.Authentication.ValidationFailed, fmt.Sprintf("Invalid loginData data type %s", loginDataType))
	}

	ctx := metadata.NewOutgoingContext(context.Background(), GRPCAccountCommonMetadata)

	response, err := GRPCAccountClient.ExchangeNEXTokenForUserData(ctx, &pb.ExchangeNEXTokenForUserDataRequest{
		GameServerIds: Config.GameServerIDs,
		Token:         token,
	})
	if err != nil {
		// * An error means the token expired or was never valid. TokenExpired makes the console fetch a new one.
		return nex.NewError(nex.ResultCodes.Authentication.TokenExpired, err.Error())
	}

	if response.TokenInfo.TokenType != 3 { // * 3 = NEX
		return nex.NewError(nex.ResultCodes.Authentication.ValidationFailed, "Invalid token")
	}

	if response.TokenInfo.SystemType != 1 && response.TokenInfo.SystemType != 2 { // * 1 = WUP, 2 = CTR
		return nex.NewError(nex.ResultCodes.Authentication.ValidationFailed, "Invalid token")
	}

	if response.TokenInfo.ExpireTime != nil && response.TokenInfo.ExpireTime.AsTime().Before(time.Now()) {
		return nex.NewError(nex.ResultCodes.Authentication.TokenExpired, "Token expired")
	}

	if types.NewPID(uint64(response.NexAccount.Pid)) != pid {
		return nex.NewError(nex.ResultCodes.Authentication.PrincipalIDUnmatched, fmt.Sprintf("Account %d expected, got %d", pid, response.NexAccount.Pid))
	}

	if response.NexAccount.AccessLevel < 0 {
		return nex.NewError(nex.ResultCodes.RendezVous.AccountDisabled, fmt.Sprintf("Account %d is banned", response.NexAccount.Pid))
	}

	return nil
}
