package order

import "time"

// TimeInForce constants
type TimeInForce string

const (
	TimeInForce_UNKNOWN_TIME_IN_FORCE TimeInForce = "UNKNOWN_TIME_IN_FORCE"
	TimeInForce_GOOD_TIL_CANCEL       TimeInForce = "GOOD_TIL_CANCEL"
	TimeInForce_FILL_OR_KILL          TimeInForce = "FILL_OR_KILL"
	TimeInForce_IMMEDIATE_OR_CANCEL   TimeInForce = "IMMEDIATE_OR_CANCEL"
	TimeInForce_POST_ONLY             TimeInForce = "POST_ONLY"
)

// Order side constants
const (
	OrderSideBuy  = "BUY"
	OrderSideSell = "SELL"
)

// Response code constants
const (
	ResponseCodeSuccess = "SUCCESS"
)

// OrderType represents the type of order
type OrderType string

const (
	OrderTypeUnknown          OrderType = "UNKNOWN_ORDER_TYPE"
	OrderTypeLimit            OrderType = "LIMIT"
	OrderTypeMarket           OrderType = "MARKET"
	OrderTypeStopLimit        OrderType = "STOP_LIMIT"
	OrderTypeStopMarket       OrderType = "STOP_MARKET"
	OrderTypeTakeProfitLimit  OrderType = "TAKE_PROFIT_LIMIT"
	OrderTypeTakeProfitMarket OrderType = "TAKE_PROFIT_MARKET"
)

// TriggerPriceType represents the price type for conditional orders
type TriggerPriceType string

const (
	TriggerPriceType_LAST_PRICE   TriggerPriceType = "LAST_PRICE"   // Use last traded price (default)
	TriggerPriceType_ORACLE_PRICE TriggerPriceType = "ORACLE_PRICE" // Use oracle price
	TriggerPriceType_INDEX_PRICE  TriggerPriceType = "INDEX_PRICE"  // Use index price
	TriggerPriceType_MARK_PRICE   TriggerPriceType = "MARK_PRICE"   // Use mark price
)

// L2Signature represents a Layer 2 signature
type L2Signature struct {
	R *string `json:"r,omitempty"`
	S *string `json:"s,omitempty"`
	V *string `json:"v,omitempty"`
}

// OrderInitialL2 holds the initial signed L2 limits preserved across amendments
// so clients can locally recompute and ecrecover-verify the creation orderHash.
type OrderInitialL2 struct {
	L2Value    *string `json:"l2Value,omitempty"`
	L2Size     *string `json:"l2Size,omitempty"`
	L2LimitFee *string `json:"l2LimitFee,omitempty"`
}

// OpenTpSl represents open take-profit/stop-loss configuration
type OpenTpSl struct {
	TriggerPrice     *string `json:"triggerPrice,omitempty"`
	TriggerPriceType *string `json:"triggerPriceType,omitempty"`
	Price            *string `json:"price,omitempty"`
	Size             *string `json:"size,omitempty"`
}

// CreateOrder represents the result of creating an order.
type CreateOrder struct {
	OrderId   *string `json:"orderId,omitempty"`
	OrderHash *string `json:"orderHash,omitempty"` // Optional EIP-712 order hash when returned by the server
}

// GetMaxCreateOrderSize represents max order size information
type GetMaxCreateOrderSize struct {
	MaxBuySize  *string `json:"maxBuySize,omitempty"`
	MaxSellSize *string `json:"maxSellSize,omitempty"`
	Ask1Price   *string `json:"ask1Price,omitempty"`
	Bid1Price   *string `json:"bid1Price,omitempty"`
}

// OrderFillTransaction represents an order fill transaction
type OrderFillTransaction struct {
	Id              *string `json:"id,omitempty"`
	OrderId         *string `json:"orderId,omitempty"`
	UserId          *string `json:"userId,omitempty"`
	AccountId       *string `json:"accountId,omitempty"`
	CoinId          *string `json:"coinId,omitempty"`
	ContractId      *string `json:"contractId,omitempty"`
	Side            *string `json:"side,omitempty"`
	FillPrice       *string `json:"fillPrice,omitempty"`
	FillSize        *string `json:"fillSize,omitempty"`
	FillValue       *string `json:"fillValue,omitempty"`
	FillFee         *string `json:"fillFee,omitempty"`
	FillType        *string `json:"fillType,omitempty"`
	MatchSequenceId *string `json:"matchSequenceId,omitempty"`
	CreatedTime     *string `json:"createdTime,omitempty"`
}

// Order represents an order
type Order struct {
	Id                        *string         `json:"id,omitempty"`
	UserId                    *string         `json:"userId,omitempty"`
	AccountId                 *string         `json:"accountId,omitempty"`
	CoinId                    *string         `json:"coinId,omitempty"`
	ContractId                *string         `json:"contractId,omitempty"`
	Side                      *string         `json:"side,omitempty"`
	Price                     *string         `json:"price,omitempty"`
	Size                      *string         `json:"size,omitempty"`
	ClientOrderId             *string         `json:"clientOrderId,omitempty"`
	Type                      *string         `json:"type,omitempty"`
	TimeInForce               *string         `json:"timeInForce,omitempty"`
	ReduceOnly                *bool           `json:"reduceOnly,omitempty"`
	TriggerPrice              *string         `json:"triggerPrice,omitempty"`
	TriggerPriceType          *string         `json:"triggerPriceType,omitempty"`
	ExpireTime                *string         `json:"expireTime,omitempty"`
	SourceKey                 *string         `json:"sourceKey,omitempty"`
	IsPositionTpsl            *bool           `json:"isPositionTpsl,omitempty"`
	IsLiquidate               *bool           `json:"isLiquidate,omitempty"`
	IsDeleverage              *bool           `json:"isDeleverage,omitempty"`
	OpenTpslParentOrderId     *string         `json:"openTpslParentOrderId,omitempty"`
	IsSetOpenTp               *bool           `json:"isSetOpenTp,omitempty"`
	OpenTp                    *OpenTpSl       `json:"openTp,omitempty"`
	IsSetOpenSl               *bool           `json:"isSetOpenSl,omitempty"`
	OpenSl                    *OpenTpSl       `json:"openSl,omitempty"`
	IsWithoutMatch            *bool           `json:"isWithoutMatch,omitempty"`
	WithoutMatchFillSize      *string         `json:"withoutMatchFillSize,omitempty"`
	WithoutMatchFillValue     *string         `json:"withoutMatchFillValue,omitempty"`
	WithoutMatchPeerAccountId *string         `json:"withoutMatchPeerAccountId,omitempty"`
	WithoutMatchPeerOrderId   *string         `json:"withoutMatchPeerOrderId,omitempty"`
	MaxLeverage               *string         `json:"maxLeverage,omitempty"`
	TakerFeeRate              *string         `json:"takerFeeRate,omitempty"`
	MakerFeeRate              *string         `json:"makerFeeRate,omitempty"`
	LiquidateFeeRate          *string         `json:"liquidateFeeRate,omitempty"`
	MarketLimitPrice          *string         `json:"marketLimitPrice,omitempty"`
	MarketLimitValue          *string         `json:"marketLimitValue,omitempty"`
	L2Nonce                   *string         `json:"l2Nonce,omitempty"`
	L2Value                   *string         `json:"l2Value,omitempty"`
	L2Size                    *string         `json:"l2Size,omitempty"`
	L2LimitFee                *string         `json:"l2LimitFee,omitempty"`
	L2ExpireTime              *string         `json:"l2ExpireTime,omitempty"`
	L2Signature               *L2Signature    `json:"l2Signature,omitempty"`
	Signer                    *string         `json:"signer,omitempty"`
	InitialL2                 *OrderInitialL2 `json:"initialL2,omitempty"`
	OrderHash                 *string         `json:"orderHash,omitempty"`
	ExtraType                 *string         `json:"extraType,omitempty"`
	ExtraDataJson             *string         `json:"extraDataJson,omitempty"`
	Status                    *string         `json:"status,omitempty"`
	MatchSequenceId           *string         `json:"matchSequenceId,omitempty"`
	TriggerTime               *string         `json:"triggerTime,omitempty"`
	TriggerPriceTime          *string         `json:"triggerPriceTime,omitempty"`
	TriggerPriceValue         *string         `json:"triggerPriceValue,omitempty"`
	CancelReason              *string         `json:"cancelReason,omitempty"`
	CumFillSize               *string         `json:"cumFillSize,omitempty"`
	CumFillValue              *string         `json:"cumFillValue,omitempty"`
	CumFillFee                *string         `json:"cumFillFee,omitempty"`
	MaxFillPrice              *string         `json:"maxFillPrice,omitempty"`
	MinFillPrice              *string         `json:"minFillPrice,omitempty"`
	CumLiquidateFee           *string         `json:"cumLiquidateFee,omitempty"`
	CumRealizePnl             *string         `json:"cumRealizePnl,omitempty"`
	CumMatchSize              *string         `json:"cumMatchSize,omitempty"`
	CumMatchValue             *string         `json:"cumMatchValue,omitempty"`
	CumMatchFee               *string         `json:"cumMatchFee,omitempty"`
	CumFailSize               *string         `json:"cumFailSize,omitempty"`
	CumFailValue              *string         `json:"cumFailValue,omitempty"`
	CumFailFee                *string         `json:"cumFailFee,omitempty"`
	CumApprovedSize           *string         `json:"cumApprovedSize,omitempty"`
	CumApprovedValue          *string         `json:"cumApprovedValue,omitempty"`
	CumApprovedFee            *string         `json:"cumApprovedFee,omitempty"`
	CreatedTime               *string         `json:"createdTime,omitempty"`
	UpdatedTime               *string         `json:"updatedTime,omitempty"`
}

// PageDataOrder represents paginated order data
type PageDataOrder struct {
	DataList           []Order `json:"dataList,omitempty"`
	NextPageOffsetData *string `json:"nextPageOffsetData,omitempty"`
}

// PageDataOrderFillTransaction represents paginated order fill transaction data
type PageDataOrderFillTransaction struct {
	DataList           []OrderFillTransaction `json:"dataList,omitempty"`
	NextPageOffsetData *string                `json:"nextPageOffsetData,omitempty"`
}

// Common filter types used across different order APIs
type OrderFilterParams struct {
	FilterCoinIdList     []string // Filter by coin IDs, empty means all coins
	FilterContractIdList []string // Filter by contract IDs, empty means all contracts
	FilterTypeList       []string // Filter by order types
	FilterStatusList     []string // Filter by order statuses
	FilterIsLiquidate    *bool    // Filter by liquidation status
	FilterIsDeleverage   *bool    // Filter by deleverage status
	FilterIsPositionTpsl *bool    // Filter by position take-profit/stop-loss status
}

// Common pagination parameters
type PaginationParams struct {
	Size       string // Size of the page, must be greater than 0 and less than or equal to 100/200
	OffsetData string // Offset data for pagination. Empty string gets the first page
}

// OrderFillTransactionParams represents parameters for getting order fill transactions
type OrderFillTransactionParams struct {
	PaginationParams
	OrderFilterParams
	FilterOrderIdList []string // Filter by order IDs, empty means all orders

	// Time filters
	FilterStartCreatedTimeInclusive uint64 // Filter start time (inclusive), 0 means from earliest
	FilterEndCreatedTimeExclusive   uint64 // Filter end time (exclusive), 0 means until latest
}

// GetActiveOrderParams represents parameters for getting active orders
type GetActiveOrderParams struct {
	PaginationParams
	OrderFilterParams

	// Time filters
	FilterStartCreatedTimeInclusive uint64 // Filter start time (inclusive), 0 means from earliest
	FilterEndCreatedTimeExclusive   uint64 // Filter end time (exclusive), 0 means until latest
}

// GetHistoryOrderParams represents parameters for getting historical orders
type GetHistoryOrderParams struct {
	PaginationParams
	OrderFilterParams

	// Time filters
	FilterStartCreatedTimeInclusive uint64 // Filter start time (inclusive), 0 means from earliest
	FilterEndCreatedTimeExclusive   uint64 // Filter end time (exclusive), 0 means until latest
}

// CreateOrderParams represents parameters for creating an order
type CreateOrderParams struct {
	ContractId    string    `json:"contractId"`
	Price         string    `json:"price"`
	Size          string    `json:"size"`
	Type          OrderType `json:"type"`
	Side          string    `json:"side"`
	ExpireTime    time.Time `json:"expireTime,omitempty"`
	ClientOrderId *string   `json:"clientOrderId"`
	TimeInForce   string    `json:"timeInForce,omitempty"`
	ReduceOnly    bool      `json:"reduceOnly,omitempty"`

	// Conditional order fields (for STOP_LIMIT, STOP_MARKET, TAKE_PROFIT_LIMIT, TAKE_PROFIT_MARKET)
	TriggerPrice     string `json:"triggerPrice,omitempty"`     // Trigger price for conditional orders
	TriggerPriceType string `json:"triggerPriceType,omitempty"` // Price type: LAST_PRICE, MARK_PRICE

	// Position TP/SL fields
	IsPositionTpsl        bool   `json:"isPositionTpsl,omitempty"`        // Whether this is a position TP/SL order
	OpenTpslParentOrderId string `json:"openTpslParentOrderId,omitempty"` // Parent order ID for open TP/SL

	// Open TP/SL on new orders
	IsSetOpenTp bool      `json:"isSetOpenTp,omitempty"` // Whether to set take profit on order creation
	OpenTp      *OpenTpSl `json:"openTp,omitempty"`      // Take profit parameters
	IsSetOpenSl bool      `json:"isSetOpenSl,omitempty"` // Whether to set stop loss on order creation
	OpenSl      *OpenTpSl `json:"openSl,omitempty"`      // Stop loss parameters

	// Additional fields
	SourceKey     string `json:"sourceKey,omitempty"`     // Source key (UUID)
	ExtraType     string `json:"extraType,omitempty"`     // Extra type for business use
	ExtraDataJson string `json:"extraDataJson,omitempty"` // Extra data in JSON format
}

// CancelOrderParams represents parameters for canceling orders
type CancelOrderParams struct {
	OrderId    string // Order ID to cancel
	ClientId   string // Client order ID to cancel
	ContractId string // Contract ID for canceling all orders
}

// AmendOrderParams represents parameters for amending an active order.
//
// When calling sdk.Client.AmendOrder on a resting LIMIT order, only OrderId and
// the field(s) you want to change (Price and/or Size) are required: ContractId,
// L2OrderHash, and the unchanged Price or Size are auto-filled from the SDK's
// local order cache (falling back to GetOrdersByID on cache miss). For
// untriggered conditional or TP/SL orders, provide TriggerPrice and
// TriggerPriceType alongside any applicable Price/Size fields.
type AmendOrderParams struct {
	ContractId       string // Optional numeric contract ID; auto-resolved by sdk.Client if empty.
	OrderId          string // Exchange order ID to amend (required).
	Price            string // Target order price aligned to the contract tick size (omit to keep current price on resting LIMIT orders).
	Size             string // Target total order size aligned to the contract step size (omit to keep current size on resting LIMIT orders).
	TriggerPrice     string // Target trigger price for untriggered conditional or TP/SL orders.
	TriggerPriceType string // Trigger price source: LAST_PRICE, ORACLE_PRICE, or INDEX_PRICE.
	ClientRequestId  string // Optional idempotency key; auto-generated if empty.
	L2ExpireTime     int64  // Optional signature expiration timestamp in milliseconds; defaults to 30 days from now.
	L2OrderHash      string // Optional 32-byte hex EIP-712 hash of the target order; auto-filled from the SDK cache when available.
}

// ChaseOrderParams represents parameters for chasing an active limit order to
// the current same-side best quote (best bid for BUY, best ask for SELL).
//
// When calling sdk.Client.ChaseOrder, only OrderId is strictly required: the SDK
// resolves ContractId, Side, and L2OrderHash from its local cache (or
// GetOrdersByID on cache miss) and fetches live top-of-book depth to compute a
// tick-aligned L2PriceBound automatically. For single-RTT execution, provide
// ContractId together with either L2PriceBound or Side + BestPrice.
type ChaseOrderParams struct {
	ContractId      string // Optional numeric contract ID; auto-resolved by sdk.Client if empty.
	OrderId         string // Exchange order ID to chase (required).
	L2PriceBound    string // Worst acceptable execution price (upper bound for BUY, lower bound for SELL). Optional if auto-calculated.
	Side            string // Optional order side ("BUY" or "SELL"); auto-resolved when cached or queried by sdk.Client.
	BestPrice       string // Optional reference best bid/ask price; fetched from live depth by sdk.Client when empty.
	PriceBoundRatio string // Optional relative protection offset (e.g. "0.05" for 5%); defaults to metadata.global.chasePriceBoundRatio or "0.05".
	ClientRequestId string // Optional idempotency key; auto-generated if empty.
	L2ExpireTime    int64  // Optional signature expiration timestamp in milliseconds; defaults to 30 days from now.
	L2OrderHash     string // Optional 32-byte hex EIP-712 hash of the target order; auto-filled from the SDK cache when available.
}

// OrderAmendment represents an order amend or chase execution record returned
// by AmendOrder, ChaseOrder, and GetOrderAmendmentByClientOrderId.
type OrderAmendment struct {
	OrderId          *string      `json:"orderId,omitempty"`
	ClientRequestId  *string      `json:"clientRequestId,omitempty"`
	Type             *string      `json:"type,omitempty"`          // AMEND or CHASE
	Status           *string      `json:"status,omitempty"`        // AMENDMENT_ACCEPTED, AMENDMENT_SUCCEEDED, or AMENDMENT_FAILED
	FailureReason    *string      `json:"failureReason,omitempty"` // Failure reason enum when Status is AMENDMENT_FAILED
	CreatedTime      *string      `json:"createdTime,omitempty"`
	UpdatedTime      *string      `json:"updatedTime,omitempty"`
	L2PriceBound     *string      `json:"l2PriceBound,omitempty"`
	L2Nonce          *string      `json:"l2Nonce,omitempty"`
	L2ExpireTime     *string      `json:"l2ExpireTime,omitempty"`
	L2Signature      *L2Signature `json:"l2Signature,omitempty"`
	L2SizeBefore     *string      `json:"l2SizeBefore,omitempty"`
	L2ValueBefore    *string      `json:"l2ValueBefore,omitempty"`
	L2LimitFeeBefore *string      `json:"l2LimitFeeBefore,omitempty"`
	MatchSequenceId  *string      `json:"matchSequenceId,omitempty"`
	L2OrderHash      *string      `json:"l2OrderHash,omitempty"`
}

// ResultOrderAmendment represents the API response for AmendOrder and ChaseOrder.
type ResultOrderAmendment struct {
	Code       string          `json:"code"`
	Data       *OrderAmendment `json:"data"`
	ErrorParam interface{}     `json:"errorParam"`
	ErrorMsg   string          `json:"msg"`
}

// ResultListOrderAmendment represents the API response for GetOrderAmendmentByClientOrderId.
type ResultListOrderAmendment struct {
	Code       string           `json:"code"`
	Data       []OrderAmendment `json:"data"`
	ErrorParam interface{}      `json:"errorParam"`
	ErrorMsg   string           `json:"msg"`
}

// ResultCreateOrder represents the result of creating an order
type ResultCreateOrder struct {
	Code       string       `json:"code"`
	Data       *CreateOrder `json:"data"`
	ErrorParam interface{}  `json:"errorParam"`
	ErrorMsg   string       `json:"msg"`
}

// ResultPageDataOrder represents paginated order data
type ResultPageDataOrder struct {
	Code       string         `json:"code"`
	Data       *PageDataOrder `json:"data"`
	ErrorParam interface{}    `json:"errorParam"`
	ErrorMsg   string         `json:"msg"`
}

// ResultPageDataOrderFillTransaction represents paginated order fill transaction data
type ResultPageDataOrderFillTransaction struct {
	Code       string                        `json:"code"`
	Data       *PageDataOrderFillTransaction `json:"data"`
	ErrorParam interface{}                   `json:"errorParam"`
	ErrorMsg   string                        `json:"msg"`
}

// ResultListOrder represents list of orders
type ResultListOrder struct {
	Code       string      `json:"code"`
	Data       []Order     `json:"data"`
	ErrorParam interface{} `json:"errorParam"`
	ErrorMsg   string      `json:"msg"`
}

// ResultGetMaxCreateOrderSize represents the result of getting max order size
type ResultGetMaxCreateOrderSize struct {
	Code       string                 `json:"code"`
	Data       *GetMaxCreateOrderSize `json:"data"`
	ErrorParam interface{}            `json:"errorParam"`
	ErrorMsg   string                 `json:"msg"`
}
