package nex

// Wii Sports Club ServiceItem protocol (0x77).
//
// On Nintendo Network this protocol fronted the eShop (ECS) for Wii Sports Club's
// in-game shop: day passes, club passes and per-sport "full version" purchases, plus a
// per-user ticket balance used by challenges. The client calls each *Request method,
// gets back a request ID, then polls the matching *Response method with that ID.
//
// The eShop is gone and the game's purchases are long settled, so this server answers
// every call with a well-formed eShop "success" so the client never blocks on it.
// Earlier stubs returned the wrong shape from GetServiceItemRightRequest (it must
// return a UInt32 request ID, not the rights themselves) and left the *Response half
// unimplemented, which reportedly leaves every sport greyed out with error 106-0112.

import (
	"fmt"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	notifications "github.com/PretendoNetwork/nex-protocols-go/v2/notifications"
	notifications_types "github.com/PretendoNetwork/nex-protocols-go/v2/notifications/types"
	service_item "github.com/PretendoNetwork/nex-protocols-go/v2/service-item/wii-sports-club"
	service_item_types "github.com/PretendoNetwork/nex-protocols-go/v2/service-item/wii-sports-club/types"

	"github.com/Protarium-Network/wii-sports-club/database"
	"github.com/Protarium-Network/wii-sports-club/globals"
)

// pendingRequest remembers what a client asked for in a *Request call so the
// matching *Response call can answer consistently.
type pendingRequest struct {
	pid    types.PID
	method uint32
	param  any
}

var (
	serviceItemRequestID atomic.Uint32
	serviceItemPending   sync.Map // map[uint32]pendingRequest
)

// rightLimitation is the limitation reported for every account right. Defaults to 0/0
// (no limitation); overridable while we learn what the client expects.
func rightLimitation() (uint32, uint32) {
	parse := func(name string) uint32 {
		value, err := strconv.ParseUint(os.Getenv(name), 10, 32)
		if err != nil {
			return 0
		}
		return uint32(value)
	}

	return parse("PN_WSC_SERVICE_ITEM_LIMITATION_TYPE"), parse("PN_WSC_SERVICE_ITEM_LIMITATION_VALUE")
}

func serviceItemLog(packet nex.PacketInterface, format string, args ...any) {
	if globals.Config.LogRMC {
		fmt.Printf("[ServiceItem] PID=%d %s\n", packet.Sender().PID(), fmt.Sprintf(format, args...))
	}
}

func eShopOK() service_item_types.ServiceItemEShopResponse {
	response := service_item_types.NewServiceItemEShopResponse()
	response.HTTPStatus = types.NewUInt32(200)
	response.ErrorCode = types.NewUInt32(0)
	response.CorrelationID = types.NewString("")
	return response
}

// serviceItemReply wraps already-serialized parameters into an RMC success response.
func serviceItemReply(packet nex.PacketInterface, callID uint32, methodID uint32, write func(stream *nex.ByteStreamOut)) (*nex.RMCMessage, *nex.Error) {
	endpoint := packet.Sender().Endpoint()
	stream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())
	if write != nil {
		write(stream)
	}

	response := nex.NewRMCSuccess(endpoint, stream.Bytes())
	response.ProtocolID = service_item.ProtocolID
	response.MethodID = methodID
	response.CallID = callID

	return response, nil
}

// beginRequest stores the parameters, replies with a fresh request ID, then tells the
// client the request is done. The client waits for that ServiceItemRequestCompleted
// notification (Param1 = request ID) before it calls the matching *Response method;
// without it a real Wii U gave up with error 106-0112 (2026-11-25). Pretendo's Team Kirby
// Clash Deluxe server does the same for its ServiceItem requests.
func beginRequest(packet nex.PacketInterface, callID uint32, methodID uint32, param any) (*nex.RMCMessage, *nex.Error) {
	requestID := serviceItemRequestID.Add(1)
	serviceItemPending.Store(requestID, pendingRequest{pid: packet.Sender().PID(), method: methodID, param: param})
	serviceItemLog(packet, "method 0x%X -> requestID %d param=%+v", methodID, requestID, param)

	notifyRequestCompleted(packet, requestID)

	return serviceItemReply(packet, callID, methodID, func(stream *nex.ByteStreamOut) {
		types.NewUInt32(requestID).WriteTo(stream)
	})
}

// notifyRequestCompleted sends ServiceItemRequestCompleted for requestID to the caller, shortly
// after the RMC reply so the client already knows the request ID when the notification lands.
func notifyRequestCompleted(packet nex.PacketInterface, requestID uint32) {
	connection := packet.Sender()
	endpoint, ok := connection.Endpoint().(*nex.PRUDPEndPoint)
	if !ok {
		return
	}
	pid := connection.PID()

	event := notifications_types.NewNotificationEvent()
	event.PIDSource = pid
	event.Type = types.NewUInt32(notifications.BuildNotificationType(notifications.NotificationCategories.ServiceItemRequestCompleted, notifications.NotificationSubTypes.ServiceItemRequestCompleted.None))
	event.Param1 = types.NewUInt32(requestID)
	event.Param2 = types.NewUInt32(1)

	go func() {
		time.Sleep(50 * time.Millisecond)
		serviceItemLog(packet, "ServiceItemRequestCompleted(requestID=%d) sent", requestID)
		common_globals.SendNotificationEvent(endpoint, event, []uint64{uint64(pid)})
	}()
}

// takeRequest returns (and forgets) the parameters stored for a request ID.
func takeRequest(packet nex.PacketInterface, requestID types.UInt32) (any, bool) {
	value, ok := serviceItemPending.LoadAndDelete(uint32(requestID))
	if !ok {
		return nil, false
	}

	request := value.(pendingRequest)
	if request.pid != packet.Sender().PID() {
		return nil, false
	}

	return request.param, true
}

func registerServiceItemProtocol(endpoint *nex.PRUDPEndPoint) {
	protocol := service_item.NewProtocol(endpoint)

	protocol.Hello = func(err error, packet nex.PacketInterface, callID uint32, name types.String) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		serviceItemLog(packet, "Hello(%q)", name)
		return serviceItemReply(packet, callID, service_item.MethodHello, func(stream *nex.ByteStreamOut) {
			name.WriteTo(stream)
		})
	}

	// * --- Rights: what the user owns ---------------------------------------------------

	protocol.GetServiceItemRightRequest = func(err error, packet nex.PacketInterface, callID uint32, param service_item_types.ServiceItemGetServiceItemRightParam) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		return beginRequest(packet, callID, service_item.MethodGetServiceItemRightRequest, param)
	}

	protocol.GetServiceItemRightResponse = func(err error, packet nex.PacketInterface, callID uint32, requestID types.UInt32) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}

		response := service_item_types.NewServiceItemGetServiceItemRightResponse()
		response.ServiceItemEShopResponse = eShopOK()

		referenceID := types.NewString("")
		if param, ok := takeRequest(packet, requestID); ok {
			referenceID = param.(service_item_types.ServiceItemGetServiceItemRightParam).ReferenceID
		}

		limitationType, limitationValue := rightLimitation()
		limitation := service_item_types.NewServiceItemLimitation()
		limitation.LimitationType = types.NewUInt32(limitationType)
		limitation.LimitationValue = types.NewUInt32(limitationValue)

		accountRight := service_item_types.NewServiceItemAccountRight()
		accountRight.PID = packet.Sender().PID()
		accountRight.Limitation = limitation

		rightInfo := service_item_types.NewServiceItemRightInfo()
		rightInfo.ReferenceID = referenceID
		rightInfo.AccountRights = types.List[service_item_types.ServiceItemAccountRight]{accountRight}

		rightInfos := service_item_types.NewServiceItemRightInfos()
		rightInfos.RightInfos = types.List[service_item_types.ServiceItemRightInfo]{rightInfo}

		response.NullableRightInfos = types.List[service_item_types.ServiceItemRightInfos]{rightInfos}

		serviceItemLog(packet, "GetServiceItemRightResponse(requestID=%d) referenceID=%q limitation=%d/%d", requestID, referenceID, limitationType, limitationValue)
		return serviceItemReply(packet, callID, service_item.MethodGetServiceItemRightResponse, func(stream *nex.ByteStreamOut) {
			response.WriteTo(stream)
		})
	}

	// * --- Shop catalogue, balance and purchases: the shop is closed ---------------------

	protocol.ListServiceItemRequest = func(err error, packet nex.PacketInterface, callID uint32, param service_item_types.ServiceItemListServiceItemParam) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		return beginRequest(packet, callID, service_item.MethodListServiceItemRequest, param)
	}

	protocol.ListServiceItemResponse = func(err error, packet nex.PacketInterface, callID uint32, requestID types.UInt32) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		takeRequest(packet, requestID)

		catalog := service_item_types.NewServiceItemCatalog()
		catalog.TotalSize = types.NewUInt32(0)
		catalog.Offset = types.NewUInt32(0)
		catalog.ListItems = types.NewList[service_item_types.ServiceItemListItem]()

		response := service_item_types.NewServiceItemListServiceItemResponse()
		response.ServiceItemEShopResponse = eShopOK()
		response.NullableCatalog = types.List[service_item_types.ServiceItemCatalog]{catalog}

		serviceItemLog(packet, "ListServiceItemResponse(requestID=%d) empty catalogue", requestID)
		return serviceItemReply(packet, callID, service_item.MethodListServiceItemResponse, func(stream *nex.ByteStreamOut) {
			response.WriteTo(stream)
		})
	}

	protocol.GetBalanceRequest = func(err error, packet nex.PacketInterface, callID uint32, param service_item_types.ServiceItemGetBalanceParam) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		return beginRequest(packet, callID, service_item.MethodGetBalanceRequest, param)
	}

	protocol.GetBalanceResponse = func(err error, packet nex.PacketInterface, callID uint32, requestID types.UInt32) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		takeRequest(packet, requestID)

		amount := service_item_types.NewServiceItemAmount()
		amount.FormattedAmount = types.NewString("$0.00")
		amount.Currency = types.NewString("USD")
		amount.RawValue = types.NewString("0")

		response := service_item_types.NewServiceItemGetBalanceResponse()
		response.ServiceItemEShopResponse = eShopOK()
		response.NullableBalance = types.List[service_item_types.ServiceItemAmount]{amount}

		serviceItemLog(packet, "GetBalanceResponse(requestID=%d) $0.00", requestID)
		return serviceItemReply(packet, callID, service_item.MethodGetBalanceResponse, func(stream *nex.ByteStreamOut) {
			response.WriteTo(stream)
		})
	}

	protocol.GetPrepurchaseInfoRequest = func(err error, packet nex.PacketInterface, callID uint32, param service_item_types.ServiceItemGetPrepurchaseInfoParam) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		return beginRequest(packet, callID, service_item.MethodGetPrepurchaseInfoRequest, param)
	}

	protocol.GetPrepurchaseInfoResponse = func(err error, packet nex.PacketInterface, callID uint32, requestID types.UInt32) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		takeRequest(packet, requestID)

		response := service_item_types.NewServiceItemGetPrepurchaseInfoResponse()
		response.ServiceItemEShopResponse = eShopOK()
		response.NullablePrepurchaseInfo = types.NewList[service_item_types.ServiceItemPrepurchaseInfo]()

		serviceItemLog(packet, "GetPrepurchaseInfoResponse(requestID=%d) none", requestID)
		return serviceItemReply(packet, callID, service_item.MethodGetPrepurchaseInfoResponse, func(stream *nex.ByteStreamOut) {
			response.WriteTo(stream)
		})
	}

	protocol.PurchaseServiceItemRequest = func(err error, packet nex.PacketInterface, callID uint32, param service_item_types.ServiceItemPurchaseServiceItemParam) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		return beginRequest(packet, callID, service_item.MethodPurchaseServiceItemRequest, param)
	}

	protocol.PurchaseServiceItemResponse = func(err error, packet nex.PacketInterface, callID uint32, requestID types.UInt32) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		takeRequest(packet, requestID)

		// * No purchases are possible any more: report the eShop as unavailable.
		response := service_item_types.NewServiceItemPurchaseServiceItemResponse()
		response.ServiceItemEShopResponse = eShopOK()
		response.HTTPStatus = types.NewUInt32(503)
		response.NullablePurchaceInfo = types.NewList[service_item_types.ServiceItemPurchaceInfo]()

		serviceItemLog(packet, "PurchaseServiceItemResponse(requestID=%d) shop closed", requestID)
		return serviceItemReply(packet, callID, service_item.MethodPurchaseServiceItemResponse, func(stream *nex.ByteStreamOut) {
			response.WriteTo(stream)
		})
	}

	protocol.GetPurchaseHistoryRequest = func(err error, packet nex.PacketInterface, callID uint32, param service_item_types.ServiceItemGetPurchaseHistoryParam) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		return beginRequest(packet, callID, service_item.MethodGetPurchaseHistoryRequest, param)
	}

	protocol.GetPurchaseHistoryResponse = func(err error, packet nex.PacketInterface, callID uint32, requestID types.UInt32) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		takeRequest(packet, requestID)

		response := service_item_types.NewServiceItemGetPurchaseHistoryResponse()
		response.ServiceItemEShopResponse = eShopOK()
		response.NullablePurchaseHistory = types.NewList[service_item_types.ServiceItemPurchaseHistory]()

		serviceItemLog(packet, "GetPurchaseHistoryResponse(requestID=%d) none", requestID)
		return serviceItemReply(packet, callID, service_item.MethodGetPurchaseHistoryResponse, func(stream *nex.ByteStreamOut) {
			response.WriteTo(stream)
		})
	}

	protocol.HTTPGetRequest = func(err error, packet nex.PacketInterface, callID uint32, param service_item_types.ServiceItemHTTPGetParam) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		return beginRequest(packet, callID, service_item.MethodHTTPGetRequest, param)
	}

	protocol.HTTPGetResponse = func(err error, packet nex.PacketInterface, callID uint32, requestID types.UInt32) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		takeRequest(packet, requestID)

		response := service_item_types.NewServiceItemHTTPGetResponse()
		response.Response = types.NewQBuffer([]byte{})

		serviceItemLog(packet, "HTTPGetResponse(requestID=%d) empty", requestID)
		return serviceItemReply(packet, callID, service_item.MethodHTTPGetResponse, func(stream *nex.ByteStreamOut) {
			response.WriteTo(stream)
		})
	}

	// * --- Notices, tickets, challenges and per-user data --------------------------------

	protocol.GetNotice = func(err error, packet nex.PacketInterface, callID uint32, param service_item_types.ServiceItemGetNoticeParam) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}

		notice := service_item_types.NewServiceItemNotice()
		notice.ScheduleID = types.NewUInt64(0)
		notice.ScheduleType = types.NewUInt32(0)
		notice.ParamInt = types.NewInt32(0)
		notice.ParamString = types.NewString("")
		notice.ParamBinary = types.NewQBuffer([]byte{})
		notice.TimeBegin = types.NewDateTime(0)
		notice.TimeEnd = types.NewDateTime(0)

		serviceItemLog(packet, "GetNotice(type=%d) none", param.NoticeType)
		return serviceItemReply(packet, callID, service_item.MethodGetNotice, func(stream *nex.ByteStreamOut) {
			notice.WriteTo(stream)
		})
	}

	protocol.UpdateAndGetTicketInfo = func(err error, packet nex.PacketInterface, callID uint32, forceRetrieveFromEShop types.Bool) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}

		serviceItemLog(packet, "UpdateAndGetTicketInfo(force=%v) no tickets, no events", forceRetrieveFromEShop)
		return serviceItemReply(packet, callID, service_item.MethodUpdateAndGetTicketInfo, func(stream *nex.ByteStreamOut) {
			types.NewList[service_item_types.ServiceItemTicketInfo]().WriteTo(stream)
			types.NewList[service_item_types.ServiceItemEvent]().WriteTo(stream)
		})
	}

	protocol.LoadUserInfo = func(err error, packet nex.PacketInterface, callID uint32) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}

		tickets, buffer, found, dbErr := database.GetServiceItemUserInfo(uint64(packet.Sender().PID()))
		if dbErr != nil {
			globals.Logger.Error(dbErr.Error())
			return nil, nex.NewError(nex.ResultCodes.Core.Unknown, "change_error")
		}

		userInfo := service_item_types.NewServiceItemUserInfo()
		userInfo.NumTotalEntryTicket = types.NewUInt32(tickets)
		userInfo.ApplicationBuffer = types.NewQBuffer(buffer)

		serviceItemLog(packet, "LoadUserInfo found=%v tickets=%d buffer=%d bytes", found, tickets, len(buffer))
		return serviceItemReply(packet, callID, service_item.MethodLoadUserInfo, func(stream *nex.ByteStreamOut) {
			userInfo.WriteTo(stream)
		})
	}

	protocol.SaveUserInfo = func(err error, packet nex.PacketInterface, callID uint32, userInfo service_item_types.ServiceItemUserInfo) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}

		if dbErr := database.SaveServiceItemUserInfo(uint64(packet.Sender().PID()), uint32(userInfo.NumTotalEntryTicket), []byte(userInfo.ApplicationBuffer)); dbErr != nil {
			globals.Logger.Error(dbErr.Error())
			return nil, nex.NewError(nex.ResultCodes.Core.Unknown, "change_error")
		}

		serviceItemLog(packet, "SaveUserInfo tickets=%d buffer=%d bytes", userInfo.NumTotalEntryTicket, len(userInfo.ApplicationBuffer))
		return serviceItemReply(packet, callID, service_item.MethodSaveUserInfo, nil)
	}

	protocol.StartChallenge = func(err error, packet nex.PacketInterface, callID uint32, param service_item_types.ServiceItemStartChallengeParam) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		serviceItemLog(packet, "StartChallenge %+v", param)
		return serviceItemReply(packet, callID, service_item.MethodStartChallenge, nil)
	}

	protocol.EndChallenge = func(err error, packet nex.PacketInterface, callID uint32, param service_item_types.ServiceItemEndChallengeParam) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}

		if dbErr := database.SaveServiceItemUserInfo(uint64(packet.Sender().PID()), uint32(param.UserInfo.NumTotalEntryTicket), []byte(param.UserInfo.ApplicationBuffer)); dbErr != nil {
			globals.Logger.Error(dbErr.Error())
		}

		serviceItemLog(packet, "EndChallenge schedule=%d", param.ChallengeScheduleID)
		return serviceItemReply(packet, callID, service_item.MethodEndChallenge, nil)
	}

	protocol.RequestTicketRestoration = func(err error, packet nex.PacketInterface, callID uint32, param service_item_types.ServiceItemRequestTicketRestorationParam) (*nex.RMCMessage, *nex.Error) {
		if err != nil {
			return nil, nex.NewError(nex.ResultCodes.Core.InvalidArgument, err.Error())
		}
		serviceItemLog(packet, "RequestTicketRestoration %+v", param)
		return serviceItemReply(packet, callID, service_item.MethodRequestTicketRestoration, nil)
	}

	endpoint.RegisterServiceProtocol(protocol)
}
