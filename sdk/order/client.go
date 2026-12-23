package order

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/edgex-Tech/edgex-golang-sdk/v2/sdk/internal"
	metadatapkg "github.com/edgex-Tech/edgex-golang-sdk/v2/sdk/metadata"
	"github.com/shopspring/decimal"
)

const orderStateCacheMaxSize = 10000

// CachedOrderState holds locally cached order metadata used to auto-populate
// omitted fields on subsequent AmendOrder and ChaseOrder calls.
type CachedOrderState struct {
	ContractID string
	Side       string
	OrderType  string
	Price      string
	Size       string
	OrderHash  string
	rawOrder   *Order
}

// HasRawOrder reports whether a queried Order record is cached for zero-trust hash verification.
func (s CachedOrderState) HasRawOrder() bool {
	return s.rawOrder != nil
}

func (s CachedOrderState) isEmpty() bool {
	return s.ContractID == "" &&
		s.Side == "" &&
		s.OrderType == "" &&
		s.Price == "" &&
		s.Size == "" &&
		s.OrderHash == "" &&
		s.rawOrder == nil
}

// Client represents the new order client without OpenAPI dependencies
type Client struct {
	c clientInterface

	cacheMu           sync.Mutex
	orderCache        map[string]CachedOrderState
	orderCacheSeq     []string
	authorizedSigners []string
}

type clientInterface interface {
	GetAccountID() int64
	GetSignerPriKey() string
	GetBaseURL() string
	ResolveSignerAddress() (string, error)
	SignTypedDataWithSignerKey(typedData internal.TypedData) (string, error)
	HttpRequest(urlStr string, method string, data map[string]interface{}, params map[string]string) (*http.Response, error)
}

// NewClient creates a new order client
func NewClient(client clientInterface) *Client {
	return &Client{
		c:          client,
		orderCache: make(map[string]CachedOrderState),
	}
}

func (c *Client) cacheOrderState(orderID string, update CachedOrderState, clearPrice bool) {
	oid := strings.TrimSpace(orderID)
	if oid == "" {
		return
	}
	c.cacheMu.Lock()
	defer c.cacheMu.Unlock()
	if c.orderCache == nil {
		c.orderCache = make(map[string]CachedOrderState)
	}
	entry, exists := c.orderCache[oid]
	if v := strings.TrimSpace(update.ContractID); v != "" {
		entry.ContractID = v
	}
	if v := strings.TrimSpace(update.Side); v != "" {
		entry.Side = v
	}
	if v := strings.TrimSpace(update.OrderType); v != "" {
		entry.OrderType = v
	}
	if v := strings.TrimSpace(update.Price); v != "" {
		entry.Price = v
	}
	if v := strings.TrimSpace(update.Size); v != "" {
		entry.Size = v
	}
	if v := strings.TrimSpace(update.OrderHash); v != "" {
		entry.OrderHash = v
	}
	if update.rawOrder != nil {
		orderCopy := *update.rawOrder
		entry.rawOrder = &orderCopy
	}
	if clearPrice {
		entry.Price = ""
	}
	if entry.isEmpty() {
		return
	}
	if !exists {
		if len(c.orderCacheSeq) >= orderStateCacheMaxSize {
			oldest := c.orderCacheSeq[0]
			c.orderCacheSeq = c.orderCacheSeq[1:]
			delete(c.orderCache, oldest)
		}
		c.orderCacheSeq = append(c.orderCacheSeq, oid)
	}
	c.orderCache[oid] = entry
}

// GetCachedOrder returns locally cached metadata for orderID, if present.
func (c *Client) GetCachedOrder(orderID string) (CachedOrderState, bool) {
	oid := strings.TrimSpace(orderID)
	if oid == "" {
		return CachedOrderState{}, false
	}
	c.cacheMu.Lock()
	defer c.cacheMu.Unlock()
	if c.orderCache == nil {
		return CachedOrderState{}, false
	}
	entry, ok := c.orderCache[oid]
	return entry, ok
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// SetAuthorizedSigners configures additional authorized EVM signer addresses for this account
// (for example, wallet owner or secondary API signers) used during zero-trust orderHash recovery.
func (c *Client) SetAuthorizedSigners(signers []string) {
	c.cacheMu.Lock()
	defer c.cacheMu.Unlock()
	copied := make([]string, 0, len(signers))
	for _, s := range signers {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			copied = append(copied, trimmed)
		}
	}
	c.authorizedSigners = copied
}

func (c *Client) authorizedSignerCandidates() []string {
	var out []string
	if addr, err := c.c.ResolveSignerAddress(); err == nil && strings.TrimSpace(addr) != "" {
		out = append(out, strings.TrimSpace(addr))
	}
	c.cacheMu.Lock()
	out = append(out, c.authorizedSigners...)
	c.cacheMu.Unlock()
	return out
}

func (c *Client) cacheOrders(orders []Order) {
	for i := range orders {
		if orders[i].Id == nil {
			continue
		}
		orderCopy := orders[i]
		// Never trust server-returned OrderHash directly; retain rawOrder so
		// AmendOrder / ChaseOrder recomputes and ecrecover-verifies the creation hash.
		c.cacheOrderState(*orders[i].Id, CachedOrderState{
			ContractID: derefString(orders[i].ContractId),
			Side:       derefString(orders[i].Side),
			OrderType:  derefString(orders[i].Type),
			Price:      derefString(orders[i].Price),
			Size:       derefString(orders[i].Size),
			rawOrder:   &orderCopy,
		}, false)
	}
}

func isHexAddress40(addr string) bool {
	trimmed := strings.TrimSpace(addr)
	if len(trimmed) != 42 || (!strings.HasPrefix(trimmed, "0x") && !strings.HasPrefix(trimmed, "0X")) {
		return false
	}
	for i := 2; i < 42; i++ {
		ch := trimmed[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return false
		}
	}
	return true
}

func orderedAuthorizedSigners(signers []string, hintedSigner string) []string {
	unique := make([]string, 0, len(signers))
	seen := make(map[string]int, len(signers))
	for _, s := range signers {
		trimmed := strings.TrimSpace(s)
		if !isHexAddress40(trimmed) {
			continue
		}
		lower := strings.ToLower(trimmed)
		if _, exists := seen[lower]; exists {
			continue
		}
		seen[lower] = len(unique)
		unique = append(unique, trimmed)
	}
	hintLower := strings.ToLower(strings.TrimSpace(hintedSigner))
	if hintLower == "" {
		return unique
	}
	idx, ok := seen[hintLower]
	if !ok || idx <= 0 {
		return unique
	}
	reordered := make([]string, 0, len(unique))
	reordered = append(reordered, unique[idx])
	reordered = append(reordered, unique[:idx]...)
	reordered = append(reordered, unique[idx+1:]...)
	return reordered
}

func scaleNonNegExact(raw string, resolution decimal.Decimal) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	d, err := decimal.NewFromString(trimmed)
	if err != nil || d.IsNegative() {
		return "", false
	}
	scaled := d.Mul(resolution)
	if !scaled.Equal(scaled.Truncate(0)) {
		return "", false
	}
	return scaled.BigInt().String(), true
}

// ResolveOrderHash locally recomputes the creation LimitOrderParams EIP-712 digest
// for ord (trying initialL2 and current l2 fields) and verifies ord.L2Signature via
// ecrecover against authorizedSigners. It never trusts ord.OrderHash from the server.
func ResolveOrderHash(
	ord *Order,
	metadata *metadatapkg.MetaData,
	accountID int64,
	authorizedSigners []string,
) (string, bool) {
	if ord == nil || ord.L2Signature == nil || metadata == nil || metadata.Global == nil {
		return "", false
	}
	candidates := orderedAuthorizedSigners(authorizedSigners, derefString(ord.Signer))
	if len(candidates) == 0 {
		return "", false
	}
	sigHex, err := internal.JoinL2SignatureHex(
		derefString(ord.L2Signature.R),
		derefString(ord.L2Signature.S),
		derefString(ord.L2Signature.V),
	)
	if err != nil {
		return "", false
	}
	contract, quoteCoin, err := resolveOrderContractAndQuoteCoin(metadata, derefString(ord.ContractId))
	if err != nil {
		return "", false
	}
	contractResolution, err := parseResolutionDecimal(contract.Resolution, contract.StarkExResolution)
	if err != nil {
		return "", false
	}
	quoteResolution, err := parseResolutionDecimal(quoteCoin.Resolution, quoteCoin.StarkExResolution)
	if err != nil {
		return "", false
	}
	nonceStr := strings.TrimSpace(derefString(ord.L2Nonce))
	if nonceStr == "" {
		return "", false
	}
	for i := 0; i < len(nonceStr); i++ {
		if nonceStr[i] < '0' || nonceStr[i] > '9' {
			return "", false
		}
	}
	expireTimeMs, err := strconv.ParseInt(strings.TrimSpace(derefString(ord.ExpireTime)), 10, 64)
	if err != nil || expireTimeMs <= 0 {
		return "", false
	}
	chainID := strings.TrimSpace(metadata.Global.NativeChainId)
	if chainID == "" {
		chainID = strings.TrimSpace(metadata.Global.ChainId)
	}
	verifyingContract := strings.TrimSpace(metadata.Global.ContractAddress)
	if chainID == "" || verifyingContract == "" {
		return "", false
	}
	typedDomain, err := internal.NewTypedDataDomain("EdgeX", "1", chainID, verifyingContract)
	if err != nil {
		return "", false
	}

	type signedTerms struct {
		l2Size     string
		l2Value    string
		l2LimitFee string
	}
	var termCandidates []signedTerms
	if ord.InitialL2 != nil {
		termCandidates = append(termCandidates, signedTerms{
			l2Size:     strings.TrimSpace(derefString(ord.InitialL2.L2Size)),
			l2Value:    strings.TrimSpace(derefString(ord.InitialL2.L2Value)),
			l2LimitFee: strings.TrimSpace(derefString(ord.InitialL2.L2LimitFee)),
		})
	}
	termCandidates = append(termCandidates, signedTerms{
		l2Size:     strings.TrimSpace(derefString(ord.L2Size)),
		l2Value:    strings.TrimSpace(derefString(ord.L2Value)),
		l2LimitFee: strings.TrimSpace(derefString(ord.L2LimitFee)),
	})

	assetCollateral := quoteCoin.CoinId
	if assetCollateral == "" {
		assetCollateral = contract.QuoteCoinId
	}
	isBuying := strings.EqualFold(strings.TrimSpace(derefString(ord.Side)), OrderSideBuy)
	seenTerms := make(map[string]struct{}, len(termCandidates))

	for _, terms := range termCandidates {
		if terms.l2Size == "" || terms.l2Value == "" {
			continue
		}
		feeStr := terms.l2LimitFee
		if feeStr == "" {
			feeStr = "0"
		}
		termKey := terms.l2Size + "|" + terms.l2Value + "|" + feeStr
		if _, dup := seenTerms[termKey]; dup {
			continue
		}
		seenTerms[termKey] = struct{}{}

		amountSynthetic, ok1 := scaleNonNegExact(terms.l2Size, contractResolution)
		amountCollateral, ok2 := scaleNonNegExact(terms.l2Value, quoteResolution)
		amountFee, ok3 := scaleNonNegExact(feeStr, quoteResolution)
		if !ok1 || !ok2 || !ok3 {
			continue
		}

		for _, signer := range candidates {
			typedData := internal.TypedData{
				Types: internal.TypedDataTypes{
					"EIP712Domain": []internal.TypedDataType{
						{Name: "name", Type: "string"},
						{Name: "version", Type: "string"},
						{Name: "chainId", Type: "uint256"},
						{Name: "verifyingContract", Type: "address"},
					},
					"OrderBase": []internal.TypedDataType{
						{Name: "nonce", Type: "uint256"},
						{Name: "signer", Type: "address"},
						{Name: "accountId", Type: "uint64"},
						{Name: "expirationTimestamp", Type: "uint256"},
					},
					"LimitOrderParams": []internal.TypedDataType{
						{Name: "base", Type: "OrderBase"},
						{Name: "amountSynthetic", Type: "int256"},
						{Name: "amountCollateral", Type: "int256"},
						{Name: "amountFee", Type: "uint256"},
						{Name: "assetIdSynthetic", Type: "uint64"},
						{Name: "assetIdCollateral", Type: "uint64"},
						{Name: "isBuyingSynthetic", Type: "bool"},
						{Name: "parentOrderHash", Type: "bytes32"},
						{Name: "subOrderIndex", Type: "uint256"},
					},
				},
				PrimaryType: "LimitOrderParams",
				Domain:      typedDomain,
				Message: internal.TypedDataMessage{
					"base": map[string]interface{}{
						"nonce":               nonceStr,
						"signer":              signer,
						"accountId":           strconv.FormatInt(accountID, 10),
						"expirationTimestamp": strconv.FormatInt(expireTimeMs/1000, 10),
					},
					"amountSynthetic":   amountSynthetic,
					"amountCollateral":  amountCollateral,
					"amountFee":         amountFee,
					"assetIdSynthetic":  contract.ContractId,
					"assetIdCollateral": assetCollateral,
					"isBuyingSynthetic": isBuying,
					"parentOrderHash":   "0x0000000000000000000000000000000000000000000000000000000000000000",
					"subOrderIndex":     "0",
				},
			}
			recovered, digest, recErr := internal.RecoverTypedDataSigner(typedData, sigHex)
			if recErr == nil && strings.EqualFold(recovered, signer) {
				return digest, true
			}
		}
	}
	return "", false
}

func (c *Client) resolveCachedOrderHash(orderID string, cached CachedOrderState, metadata *metadatapkg.MetaData) string {
	if strings.TrimSpace(cached.OrderHash) != "" {
		return strings.TrimSpace(cached.OrderHash)
	}
	if cached.rawOrder == nil {
		return ""
	}
	hash, ok := ResolveOrderHash(cached.rawOrder, metadata, c.c.GetAccountID(), c.authorizedSignerCandidates())
	if !ok {
		return ""
	}
	c.cacheOrderState(orderID, CachedOrderState{OrderHash: hash}, false)
	return hash
}

// CreateOrder creates a new order with the given parameters
func (c *Client) CreateOrder(ctx context.Context, params *CreateOrderParams, metadata *metadatapkg.MetaData, l2Price decimal.Decimal) (*ResultCreateOrder, error) {
	// Set default TimeInForce based on order type if not specified
	if params.TimeInForce == "" {
		switch params.Type {
		case OrderTypeMarket, OrderTypeStopMarket, OrderTypeTakeProfitMarket:
			params.TimeInForce = string(TimeInForce_IMMEDIATE_OR_CANCEL)
		case OrderTypeLimit, OrderTypeStopLimit, OrderTypeTakeProfitLimit:
			params.TimeInForce = string(TimeInForce_GOOD_TIL_CANCEL)
		}
	}

	contract, quoteCoin, err := resolveOrderContractAndQuoteCoin(metadata, params.ContractId)
	if err != nil {
		return nil, err
	}

	// V2 only - use EIP-712 signature
	return c.createOrderV2(ctx, params, metadata, contract, quoteCoin, l2Price)
}

func resolveOrderContractAndQuoteCoin(metadata *metadatapkg.MetaData, contractID string) (*metadatapkg.Contract, *metadatapkg.Coin, error) {
	var contract *metadatapkg.Contract
	if metadata != nil && metadata.ContractList != nil {
		for i := range metadata.ContractList {
			if metadata.ContractList[i].ContractId == contractID {
				contract = &metadata.ContractList[i]
				break
			}
		}
	}
	if contract == nil {
		return nil, nil, fmt.Errorf("contract not found: %s", contractID)
	}

	var quoteCoin *metadatapkg.Coin
	if metadata != nil && metadata.CoinList != nil {
		for i := range metadata.CoinList {
			if metadata.CoinList[i].CoinId == contract.QuoteCoinId {
				quoteCoin = &metadata.CoinList[i]
				break
			}
		}
	}
	if quoteCoin == nil {
		return nil, nil, fmt.Errorf("coin not found: %s", contract.QuoteCoinId)
	}

	return contract, quoteCoin, nil
}

func parseResolutionDecimal(resolution string, starkExResolution string) (decimal.Decimal, error) {
	candidates := []string{
		strings.TrimSpace(resolution),
		strings.TrimSpace(starkExResolution),
	}

	var parseErrors []string
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}

		lower := strings.ToLower(candidate)
		if strings.HasPrefix(lower, "0x") {
			resolutionBig, err := internal.HexToBigInteger(candidate)
			if err != nil {
				parseErrors = append(parseErrors, fmt.Sprintf("hex(%s): %v", candidate, err))
				continue
			}
			return decimal.NewFromBigInt(resolutionBig, 0), nil
		}

		res, err := decimal.NewFromString(candidate)
		if err != nil {
			parseErrors = append(parseErrors, fmt.Sprintf("decimal(%s): %v", candidate, err))
			continue
		}
		return res, nil
	}

	if len(parseErrors) == 0 {
		return decimal.Zero, fmt.Errorf("resolution is empty")
	}
	return decimal.Zero, fmt.Errorf("failed to parse resolution: %s", strings.Join(parseErrors, "; "))
}

func parseMaxFeeRate(contract *metadatapkg.Contract) (decimal.Decimal, error) {
	if contract == nil {
		return decimal.Zero, fmt.Errorf("contract is nil")
	}

	defaultRate, _ := decimal.NewFromString("0.001")
	takerRate := defaultRate
	if strings.TrimSpace(contract.DefaultTakerFeeRate) != "" {
		parsed, err := decimal.NewFromString(contract.DefaultTakerFeeRate)
		if err != nil {
			return decimal.Zero, fmt.Errorf("failed to parse default taker fee rate: %w", err)
		}
		takerRate = parsed
	}

	makerRate := takerRate
	if strings.TrimSpace(contract.DefaultMakerFeeRate) != "" {
		parsed, err := decimal.NewFromString(contract.DefaultMakerFeeRate)
		if err != nil {
			return decimal.Zero, fmt.Errorf("failed to parse default maker fee rate: %w", err)
		}
		makerRate = parsed
	}

	if makerRate.GreaterThan(takerRate) {
		return makerRate, nil
	}
	return takerRate, nil
}

func (c *Client) createOrderV2(ctx context.Context, params *CreateOrderParams, metadata *metadatapkg.MetaData, contract *metadatapkg.Contract, quoteCoin *metadatapkg.Coin, l2Price decimal.Decimal) (*ResultCreateOrder, error) {
	if contract == nil || quoteCoin == nil {
		return nil, fmt.Errorf("contract/quote coin is nil")
	}

	if c.c.GetSignerPriKey() == "" {
		return nil, fmt.Errorf("trading private key is required for v2 EIP-712 order signing")
	}

	size, err := decimal.NewFromString(params.Size)
	if err != nil {
		return nil, fmt.Errorf("failed to parse size: %w", err)
	}

	l2Value := l2Price.Mul(size)

	feeRate, err := parseMaxFeeRate(contract)
	if err != nil {
		return nil, err
	}
	limitFee := l2Value.Mul(feeRate).Ceil()

	contractResolution, err := parseResolutionDecimal(contract.Resolution, contract.StarkExResolution)
	if err != nil {
		return nil, fmt.Errorf("failed to parse contract resolution: %w", err)
	}
	quoteResolution, err := parseResolutionDecimal(quoteCoin.Resolution, quoteCoin.StarkExResolution)
	if err != nil {
		return nil, fmt.Errorf("failed to parse quote coin resolution: %w", err)
	}

	amountSynthetic := size.Mul(contractResolution).BigInt()
	amountCollateral := l2Value.Mul(quoteResolution).BigInt()
	amountFee := limitFee.Mul(quoteResolution).BigInt()

	clientOrderID := internal.GetRandomClientId()
	if params.ClientOrderId != nil && strings.TrimSpace(*params.ClientOrderId) != "" {
		clientOrderID = *params.ClientOrderId
	}
	l2Nonce := internal.CalcNonce(clientOrderID)

	nowMillis := time.Now().UnixMilli()
	const orderExpireWindowMillis int64 = 30 * 24 * 60 * 60 * 1000
	const l1OffsetMillis int64 = 8 * 24 * 60 * 60 * 1000

	l2ExpireTime := nowMillis + orderExpireWindowMillis
	expireTime := l2ExpireTime - l1OffsetMillis
	if !params.ExpireTime.IsZero() {
		expireTime = params.ExpireTime.UnixMilli()
		l2ExpireTime = expireTime + l1OffsetMillis
	}

	tradingSigner, err := c.c.ResolveSignerAddress()
	if err != nil {
		return nil, fmt.Errorf("failed to resolve trading signer address: %w", err)
	}

	chainID := ""
	verifyingContract := ""
	if metadata != nil && metadata.Global != nil {
		chainID = strings.TrimSpace(metadata.Global.NativeChainId)
		if chainID == "" {
			chainID = strings.TrimSpace(metadata.Global.ChainId)
		}
		verifyingContract = strings.TrimSpace(metadata.Global.ContractAddress)
	}

	if chainID == "" {
		return nil, fmt.Errorf("metadata.global.nativeChainId/chainId is required for v2 order signing")
	}
	if verifyingContract == "" {
		return nil, fmt.Errorf("metadata.global.contractAddress is required for v2 order signing")
	}

	typedDomain, err := internal.NewTypedDataDomain("EdgeX", "1", chainID, verifyingContract)
	if err != nil {
		return nil, fmt.Errorf("failed to build typed data domain: %w", err)
	}

	typedData := internal.TypedData{
		Types: internal.TypedDataTypes{
			"EIP712Domain": []internal.TypedDataType{
				{Name: "name", Type: "string"},
				{Name: "version", Type: "string"},
				{Name: "chainId", Type: "uint256"},
				{Name: "verifyingContract", Type: "address"},
			},
			"OrderBase": []internal.TypedDataType{
				{Name: "nonce", Type: "uint256"},
				{Name: "signer", Type: "address"},
				{Name: "accountId", Type: "uint64"},
				{Name: "expirationTimestamp", Type: "uint256"},
			},
			"LimitOrderParams": []internal.TypedDataType{
				{Name: "base", Type: "OrderBase"},
				{Name: "amountSynthetic", Type: "int256"},
				{Name: "amountCollateral", Type: "int256"},
				{Name: "amountFee", Type: "uint256"},
				{Name: "assetIdSynthetic", Type: "uint64"},
				{Name: "assetIdCollateral", Type: "uint64"},
				{Name: "isBuyingSynthetic", Type: "bool"},
				{Name: "parentOrderHash", Type: "bytes32"},
				{Name: "subOrderIndex", Type: "uint256"},
			},
		},
		PrimaryType: "LimitOrderParams",
		Domain:      typedDomain,
		Message: internal.TypedDataMessage{
			"base": map[string]interface{}{
				"nonce":               strconv.FormatInt(l2Nonce, 10),
				"signer":              tradingSigner,
				"accountId":           strconv.FormatInt(c.c.GetAccountID(), 10),
				"expirationTimestamp": strconv.FormatInt(expireTime/1000, 10),
			},
			"amountSynthetic":  amountSynthetic.String(),
			"amountCollateral": amountCollateral.String(),
			"amountFee":        amountFee.String(),
			"assetIdSynthetic": contract.ContractId,
			"assetIdCollateral": func() string {
				if quoteCoin.CoinId != "" {
					return quoteCoin.CoinId
				}
				return contract.QuoteCoinId
			}(),
			"isBuyingSynthetic": params.Side == OrderSideBuy,
			"parentOrderHash":   "0x0000000000000000000000000000000000000000000000000000000000000000",
			"subOrderIndex":     "0",
		},
	}

	l2Signature, err := c.c.SignTypedDataWithSignerKey(typedData)
	if err != nil {
		return nil, fmt.Errorf("failed to sign v2 order typed data: %w", err)
	}
	localOrderHash, _ := internal.HashTypedData(typedData)

	price := params.Price
	if params.Type == OrderTypeMarket || params.Type == OrderTypeStopMarket || params.Type == OrderTypeTakeProfitMarket {
		price = "0"
	}

	body := map[string]interface{}{
		"accountId":     strconv.FormatInt(c.c.GetAccountID(), 10),
		"contractId":    params.ContractId,
		"price":         price,
		"size":          params.Size,
		"type":          string(params.Type),
		"side":          params.Side,
		"timeInForce":   params.TimeInForce,
		"clientOrderId": clientOrderID,
		"expireTime":    strconv.FormatInt(expireTime, 10),
		"l2Nonce":       strconv.FormatInt(l2Nonce, 10),
		"l2Signature":   l2Signature,
		"l2ExpireTime":  strconv.FormatInt(l2ExpireTime, 10),
		"l2Value":       l2Value.String(),
		"l2Size":        params.Size,
		"l2LimitFee":    limitFee.String(),
		"reduceOnly":    params.ReduceOnly,
	}

	// Add conditional order fields (for STOP_LIMIT, STOP_MARKET, TAKE_PROFIT_LIMIT, TAKE_PROFIT_MARKET)
	if params.TriggerPrice != "" {
		body["triggerPrice"] = params.TriggerPrice
	}
	if params.TriggerPriceType != "" {
		body["triggerPriceType"] = params.TriggerPriceType
	}

	// Add position TP/SL fields
	if params.IsPositionTpsl {
		body["isPositionTpsl"] = params.IsPositionTpsl
	}
	if params.OpenTpslParentOrderId != "" {
		body["openTpslParentOrderId"] = params.OpenTpslParentOrderId
	}

	// Add open TP/SL on new orders
	if params.IsSetOpenTp {
		body["isSetOpenTp"] = params.IsSetOpenTp
		if params.OpenTp != nil {
			body["openTp"] = params.OpenTp
		}
	}
	if params.IsSetOpenSl {
		body["isSetOpenSl"] = params.IsSetOpenSl
		if params.OpenSl != nil {
			body["openSl"] = params.OpenSl
		}
	}

	// Add additional fields
	if params.SourceKey != "" {
		body["sourceKey"] = params.SourceKey
	}
	if params.ExtraType != "" {
		body["extraType"] = params.ExtraType
	}
	if params.ExtraDataJson != "" {
		body["extraDataJson"] = params.ExtraDataJson
	}

	res, err := c.postCreateOrder(ctx, body)
	if err != nil {
		return nil, err
	}
	if res != nil && res.Data != nil && res.Data.OrderId != nil {
		// Always cache the locally computed EIP-712 digest (zero-trust; never let a server response override it).
		c.cacheOrderState(*res.Data.OrderId, CachedOrderState{
			ContractID: params.ContractId,
			Side:       params.Side,
			OrderType:  string(params.Type),
			Price:      price,
			Size:       params.Size,
			OrderHash:  localOrderHash,
		}, false)
	}
	return res, nil
}

func (c *Client) postCreateOrder(ctx context.Context, body map[string]interface{}) (*ResultCreateOrder, error) {
	_ = ctx
	url := fmt.Sprintf("%s/api/v2/private/order/createOrder", c.c.GetBaseURL())
	resp, err := c.c.HttpRequest(url, "POST", body, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create order: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var result ResultCreateOrder
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if result.Code != "SUCCESS" {
		return nil, fmt.Errorf("request failed with code: %s", result.Code)
	}

	return &result, nil
}

const (
	amendOperationAmend = "1"
	amendOperationChase = "2"
)

var priceTypeNumbers = map[string]string{
	"":                   "0",
	"UNKNOWN_PRICE_TYPE": "0",
	"ORACLE_PRICE":       "1",
	"INDEX_PRICE":        "2",
	"LAST_PRICE":         "3",
	"ASK1_PRICE":         "4",
	"BID1_PRICE":         "5",
	"OPEN_INTEREST":      "6",
	"MARK_PRICE":         "7",
}

// CalculateChasePriceBound calculates the tick-aligned protection price bound for a chase order.
// BUY rounds down (floor) to tickSize; SELL rounds up (ceil) to tickSize.
func CalculateChasePriceBound(side string, bestPrice, tickSize, ratio decimal.Decimal) (string, error) {
	if !bestPrice.IsPositive() {
		return "", fmt.Errorf("best price must be positive")
	}
	if !tickSize.IsPositive() {
		return "", fmt.Errorf("tick size must be positive")
	}
	if ratio.IsNegative() {
		return "", fmt.Errorf("ratio must be non-negative")
	}

	one := decimal.NewFromInt(1)
	var bound decimal.Decimal
	switch strings.ToUpper(strings.TrimSpace(side)) {
	case OrderSideBuy:
		raw := bestPrice.Mul(one.Add(ratio))
		bound = raw.Div(tickSize).Floor().Mul(tickSize)
	case OrderSideSell:
		raw := bestPrice.Mul(one.Sub(ratio))
		bound = raw.Div(tickSize).Ceil().Mul(tickSize)
	default:
		return "", fmt.Errorf("invalid order side: %s", side)
	}
	return bound.String(), nil
}

func scaleOptionalDecimal(value string, resolution decimal.Decimal) (string, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "0", nil
	}
	parsed, err := decimal.NewFromString(text)
	if err != nil {
		return "", fmt.Errorf("invalid decimal %q: %w", value, err)
	}
	return parsed.Mul(resolution).BigInt().String(), nil
}

func (c *Client) buildAmendmentTypedData(
	metadata *metadatapkg.MetaData,
	contractID string,
	orderID string,
	clientRequestID string,
	operation string,
	price string,
	size string,
	triggerPrice string,
	triggerPriceType string,
	l2Nonce int64,
	l2ExpireTime int64,
	l2OrderHash string,
) (internal.TypedData, string, error) {
	contract, quoteCoin, err := resolveOrderContractAndQuoteCoin(metadata, contractID)
	if err != nil {
		return internal.TypedData{}, "", err
	}
	if c.c.GetSignerPriKey() == "" {
		return internal.TypedData{}, "", fmt.Errorf("trading private key is required for v2 EIP-712 order signing")
	}

	contractResolution, err := parseResolutionDecimal(contract.Resolution, contract.StarkExResolution)
	if err != nil {
		return internal.TypedData{}, "", fmt.Errorf("failed to parse contract resolution: %w", err)
	}
	quoteResolution, err := parseResolutionDecimal(quoteCoin.Resolution, quoteCoin.StarkExResolution)
	if err != nil {
		return internal.TypedData{}, "", fmt.Errorf("failed to parse quote coin resolution: %w", err)
	}

	priceScaled, err := scaleOptionalDecimal(price, quoteResolution)
	if err != nil {
		return internal.TypedData{}, "", fmt.Errorf("failed to scale price: %w", err)
	}
	sizeScaled, err := scaleOptionalDecimal(size, contractResolution)
	if err != nil {
		return internal.TypedData{}, "", fmt.Errorf("failed to scale size: %w", err)
	}
	triggerPriceScaled, err := scaleOptionalDecimal(triggerPrice, quoteResolution)
	if err != nil {
		return internal.TypedData{}, "", fmt.Errorf("failed to scale trigger price: %w", err)
	}

	priceTypeNum, ok := priceTypeNumbers[strings.TrimSpace(triggerPriceType)]
	if !ok {
		return internal.TypedData{}, "", fmt.Errorf("invalid trigger price type: %s", triggerPriceType)
	}

	tradingSigner, err := c.c.ResolveSignerAddress()
	if err != nil {
		return internal.TypedData{}, "", fmt.Errorf("failed to resolve trading signer address: %w", err)
	}

	chainID := ""
	verifyingContract := ""
	if metadata != nil && metadata.Global != nil {
		chainID = strings.TrimSpace(metadata.Global.NativeChainId)
		if chainID == "" {
			chainID = strings.TrimSpace(metadata.Global.ChainId)
		}
		verifyingContract = strings.TrimSpace(metadata.Global.ContractAddress)
	}
	if chainID == "" {
		return internal.TypedData{}, "", fmt.Errorf("metadata.global.nativeChainId/chainId is required for v2 order signing")
	}
	if verifyingContract == "" {
		return internal.TypedData{}, "", fmt.Errorf("metadata.global.contractAddress is required for v2 order signing")
	}

	typedDomain, err := internal.NewTypedDataDomain("EdgeX", "1", chainID, verifyingContract)
	if err != nil {
		return internal.TypedData{}, "", fmt.Errorf("failed to build typed data domain: %w", err)
	}

	clientRequestIDHash := internal.Keccak256Hex([]byte(clientRequestID))
	normalizedOrderHash := ""
	amendFields := []internal.TypedDataType{
		{Name: "accountId", Type: "uint64"},
		{Name: "orderId", Type: "uint64"},
	}
	message := internal.TypedDataMessage{
		"accountId":           strconv.FormatInt(c.c.GetAccountID(), 10),
		"orderId":             strings.TrimSpace(orderID),
		"clientRequestIdHash": clientRequestIDHash,
		"operation":           operation,
		"price":               priceScaled,
		"size":                sizeScaled,
		"triggerPrice":        triggerPriceScaled,
		"triggerPriceType":    priceTypeNum,
		"nonce":               strconv.FormatInt(l2Nonce, 10),
		"expirationTimestamp": strconv.FormatInt(l2ExpireTime/1000, 10),
		"signer":              tradingSigner,
	}

	if strings.TrimSpace(l2OrderHash) != "" {
		normalizedOrderHash, err = internal.NormalizeBytes32Hex(l2OrderHash)
		if err != nil {
			return internal.TypedData{}, "", fmt.Errorf("invalid l2OrderHash: %w", err)
		}
		amendFields = append(amendFields, internal.TypedDataType{Name: "orderHash", Type: "bytes32"})
		message["orderHash"] = normalizedOrderHash
	}
	amendFields = append(amendFields,
		internal.TypedDataType{Name: "clientRequestIdHash", Type: "bytes32"},
		internal.TypedDataType{Name: "operation", Type: "uint8"},
		internal.TypedDataType{Name: "price", Type: "int256"},
		internal.TypedDataType{Name: "size", Type: "int256"},
		internal.TypedDataType{Name: "triggerPrice", Type: "int256"},
		internal.TypedDataType{Name: "triggerPriceType", Type: "uint8"},
		internal.TypedDataType{Name: "nonce", Type: "uint256"},
		internal.TypedDataType{Name: "expirationTimestamp", Type: "uint256"},
		internal.TypedDataType{Name: "signer", Type: "address"},
	)

	typedData := internal.TypedData{
		Types: internal.TypedDataTypes{
			"EIP712Domain": []internal.TypedDataType{
				{Name: "name", Type: "string"},
				{Name: "version", Type: "string"},
				{Name: "chainId", Type: "uint256"},
				{Name: "verifyingContract", Type: "address"},
			},
			"AmendOrderParams": amendFields,
		},
		PrimaryType: "AmendOrderParams",
		Domain:      typedDomain,
		Message:     message,
	}
	return typedData, normalizedOrderHash, nil
}

// AmendOrder signs and submits an order amendment request (POST /api/v2/private/order/amendOrder).
//
// Automatically fills omitted ContractId and L2OrderHash from the client's
// local order cache populated by previous CreateOrder and order-query calls.
// For cached resting LIMIT orders (when TriggerPrice and TriggerPriceType are
// empty), omitting either Price or Size reuses the cached value for the
// unchanged field.
func (c *Client) AmendOrder(ctx context.Context, params *AmendOrderParams, metadata *metadatapkg.MetaData) (*ResultOrderAmendment, error) {
	if params == nil {
		return nil, fmt.Errorf("amend order params is nil")
	}
	if strings.TrimSpace(params.OrderId) == "" {
		return nil, fmt.Errorf("orderId is required")
	}

	cached, _ := c.GetCachedOrder(params.OrderId)
	contractID := strings.TrimSpace(params.ContractId)
	if contractID == "" {
		contractID = cached.ContractID
	}
	if contractID == "" {
		return nil, fmt.Errorf("contractId is required")
	}

	triggerPrice := strings.TrimSpace(params.TriggerPrice)
	triggerPriceType := strings.TrimSpace(params.TriggerPriceType)
	price := strings.TrimSpace(params.Price)
	size := strings.TrimSpace(params.Size)
	if triggerPrice == "" && triggerPriceType == "" && cached.OrderType == string(OrderTypeLimit) {
		if price == "" {
			price = cached.Price
		}
		if size == "" {
			size = cached.Size
		}
	}

	clientRequestID := strings.TrimSpace(params.ClientRequestId)
	if clientRequestID == "" {
		clientRequestID = internal.GetRandomClientId()
	}
	l2Nonce := internal.CalcNonce(clientRequestID)

	const orderExpireWindowMillis int64 = 30 * 24 * 60 * 60 * 1000
	l2ExpireTime := params.L2ExpireTime
	if l2ExpireTime <= 0 {
		l2ExpireTime = time.Now().UnixMilli() + orderExpireWindowMillis
	}

	orderHash := strings.TrimSpace(params.L2OrderHash)
	if orderHash == "" {
		orderHash = c.resolveCachedOrderHash(params.OrderId, cached, metadata)
	}

	typedData, normalizedOrderHash, err := c.buildAmendmentTypedData(
		metadata,
		contractID,
		params.OrderId,
		clientRequestID,
		amendOperationAmend,
		price,
		size,
		triggerPrice,
		triggerPriceType,
		l2Nonce,
		l2ExpireTime,
		orderHash,
	)
	if err != nil {
		return nil, err
	}

	l2Signature, err := c.c.SignTypedDataWithSignerKey(typedData)
	if err != nil {
		return nil, fmt.Errorf("failed to sign amend order typed data: %w", err)
	}

	body := map[string]interface{}{
		"accountId":       strconv.FormatInt(c.c.GetAccountID(), 10),
		"orderId":         strings.TrimSpace(params.OrderId),
		"clientRequestId": clientRequestID,
		"l2Nonce":         strconv.FormatInt(l2Nonce, 10),
		"l2ExpireTime":    strconv.FormatInt(l2ExpireTime, 10),
		"l2Signature":     l2Signature,
	}
	if size != "" {
		body["size"] = size
	}
	if price != "" {
		body["price"] = price
	}
	if triggerPrice != "" {
		body["triggerPrice"] = triggerPrice
	}
	if triggerPriceType != "" {
		body["triggerPriceType"] = triggerPriceType
	}
	if normalizedOrderHash != "" {
		body["l2OrderHash"] = normalizedOrderHash
	}

	res, err := c.postOrderAmendment(ctx, "/api/v2/private/order/amendOrder", body)
	if err != nil {
		return nil, err
	}
	c.cacheOrderState(params.OrderId, CachedOrderState{
		ContractID: contractID,
		Price:      price,
		Size:       size,
		OrderHash:  normalizedOrderHash,
	}, false)
	return res, nil
}

func resolveChasePriceBound(params *ChaseOrderParams, contractID, side string, metadata *metadatapkg.MetaData) (string, error) {
	if explicit := strings.TrimSpace(params.L2PriceBound); explicit != "" {
		return explicit, nil
	}
	if strings.TrimSpace(side) == "" || strings.TrimSpace(params.BestPrice) == "" {
		return "", fmt.Errorf("either l2PriceBound or both side and bestPrice must be provided")
	}

	contract, _, err := resolveOrderContractAndQuoteCoin(metadata, contractID)
	if err != nil {
		return "", err
	}
	bestPrice, err := decimal.NewFromString(strings.TrimSpace(params.BestPrice))
	if err != nil {
		return "", fmt.Errorf("invalid bestPrice %q: %w", params.BestPrice, err)
	}
	tickSize, err := decimal.NewFromString(strings.TrimSpace(contract.TickSize))
	if err != nil {
		return "", fmt.Errorf("invalid contract tickSize %q: %w", contract.TickSize, err)
	}

	ratioText := strings.TrimSpace(params.PriceBoundRatio)
	if ratioText == "" && metadata != nil && metadata.Global != nil {
		ratioText = strings.TrimSpace(metadata.Global.ChasePriceBoundRatio)
	}
	if ratioText == "" {
		ratioText = "0.05"
	}
	ratio, err := decimal.NewFromString(ratioText)
	if err != nil {
		return "", fmt.Errorf("invalid chase price bound ratio %q: %w", ratioText, err)
	}

	return CalculateChasePriceBound(side, bestPrice, tickSize, ratio)
}

// ChaseOrder signs and submits a chase order request (POST /api/v2/private/order/chaseOrder).
//
// Automatically fills omitted ContractId, Side, and L2OrderHash from the
// client's local order cache when available. If params.L2PriceBound is empty,
// computes a tick-aligned protection bound from Side, params.BestPrice, the
// contract's TickSize, and params.PriceBoundRatio (defaulting to
// metadata.Global.ChasePriceBoundRatio or "0.05").
func (c *Client) ChaseOrder(ctx context.Context, params *ChaseOrderParams, metadata *metadatapkg.MetaData) (*ResultOrderAmendment, error) {
	if params == nil {
		return nil, fmt.Errorf("chase order params is nil")
	}
	if strings.TrimSpace(params.OrderId) == "" {
		return nil, fmt.Errorf("orderId is required")
	}

	cached, _ := c.GetCachedOrder(params.OrderId)
	contractID := strings.TrimSpace(params.ContractId)
	if contractID == "" {
		contractID = cached.ContractID
	}
	if contractID == "" {
		return nil, fmt.Errorf("contractId is required")
	}
	side := strings.TrimSpace(params.Side)
	if side == "" {
		side = cached.Side
	}

	priceBound, err := resolveChasePriceBound(params, contractID, side, metadata)
	if err != nil {
		return nil, err
	}

	clientRequestID := strings.TrimSpace(params.ClientRequestId)
	if clientRequestID == "" {
		clientRequestID = internal.GetRandomClientId()
	}
	l2Nonce := internal.CalcNonce(clientRequestID)

	const orderExpireWindowMillis int64 = 30 * 24 * 60 * 60 * 1000
	l2ExpireTime := params.L2ExpireTime
	if l2ExpireTime <= 0 {
		l2ExpireTime = time.Now().UnixMilli() + orderExpireWindowMillis
	}

	orderHash := strings.TrimSpace(params.L2OrderHash)
	if orderHash == "" {
		orderHash = c.resolveCachedOrderHash(params.OrderId, cached, metadata)
	}

	typedData, normalizedOrderHash, err := c.buildAmendmentTypedData(
		metadata,
		contractID,
		params.OrderId,
		clientRequestID,
		amendOperationChase,
		priceBound,
		"",
		"",
		"",
		l2Nonce,
		l2ExpireTime,
		orderHash,
	)
	if err != nil {
		return nil, err
	}

	l2Signature, err := c.c.SignTypedDataWithSignerKey(typedData)
	if err != nil {
		return nil, fmt.Errorf("failed to sign chase order typed data: %w", err)
	}

	body := map[string]interface{}{
		"accountId":       strconv.FormatInt(c.c.GetAccountID(), 10),
		"orderId":         strings.TrimSpace(params.OrderId),
		"clientRequestId": clientRequestID,
		"l2PriceBound":    priceBound,
		"l2Nonce":         strconv.FormatInt(l2Nonce, 10),
		"l2ExpireTime":    strconv.FormatInt(l2ExpireTime, 10),
		"l2Signature":     l2Signature,
	}
	if normalizedOrderHash != "" {
		body["l2OrderHash"] = normalizedOrderHash
	}

	res, err := c.postOrderAmendment(ctx, "/api/v2/private/order/chaseOrder", body)
	if err != nil {
		return nil, err
	}
	// A chase moves the resting price to live top-of-book; clear cached price
	// so a subsequent partial size-only amend refreshes the authoritative price.
	c.cacheOrderState(params.OrderId, CachedOrderState{
		ContractID: contractID,
		Side:       side,
		OrderHash:  normalizedOrderHash,
	}, true)
	return res, nil
}

func (c *Client) postOrderAmendment(ctx context.Context, path string, body map[string]interface{}) (*ResultOrderAmendment, error) {
	_ = ctx
	url := fmt.Sprintf("%s%s", c.c.GetBaseURL(), path)
	resp, err := c.c.HttpRequest(url, "POST", body, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to submit order amendment: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var result ResultOrderAmendment
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}
	if result.Code != "SUCCESS" {
		return nil, fmt.Errorf("request failed with code: %s", result.Code)
	}
	return &result, nil
}

// GetOrderAmendmentByClientOrderId retrieves order amendments by client request IDs.
func (c *Client) GetOrderAmendmentByClientOrderId(ctx context.Context, clientRequestIDs []string) (*ResultListOrderAmendment, error) {
	_ = ctx
	if len(clientRequestIDs) == 0 {
		return nil, fmt.Errorf("client request IDs must not be empty")
	}

	url := fmt.Sprintf("%s/api/v2/private/order/getOrderAmendmentByClientOrderId", c.c.GetBaseURL())
	queryParams := map[string]string{
		"accountId":           strconv.FormatInt(c.c.GetAccountID(), 10),
		"clientRequestIdList": strings.Join(clientRequestIDs, ","),
	}

	resp, err := c.c.HttpRequest(url, "GET", nil, queryParams)
	if err != nil {
		return nil, fmt.Errorf("failed to get order amendments: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var result ResultListOrderAmendment
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}
	if result.Code != "SUCCESS" {
		return nil, fmt.Errorf("request failed with code: %s", result.Code)
	}
	return &result, nil
}

func joinOptionalBoolFilter(value *bool) string {
	if value == nil {
		return ""
	}
	return strconv.FormatBool(*value)
}

// CancelOrder cancels a specific order
func (c *Client) CancelOrder(ctx context.Context, params *CancelOrderParams) (interface{}, error) {
	var url string
	accountID := strconv.FormatInt(c.c.GetAccountID(), 10)

	var body map[string]interface{}

	if params.OrderId != "" {
		url = fmt.Sprintf("%s/api/v2/private/order/cancelOrderById", c.c.GetBaseURL())
		body = map[string]interface{}{
			"accountId":   accountID,
			"orderIdList": []string{params.OrderId},
		}
	} else if params.ClientId != "" {
		url = fmt.Sprintf("%s/api/v2/private/order/cancelOrderByClientOrderId", c.c.GetBaseURL())
		body = map[string]interface{}{
			"accountId":         accountID,
			"clientOrderIdList": []string{params.ClientId},
		}
	} else if params.ContractId != "" {
		url = fmt.Sprintf("%s/api/v2/private/order/cancelAllOrder", c.c.GetBaseURL())
		body = map[string]interface{}{
			"accountId":            accountID,
			"filterContractIdList": []string{params.ContractId},
		}
	} else {
		return nil, fmt.Errorf("must provide either OrderId, ClientId, or ContractId")
	}

	resp, err := c.c.HttpRequest(url, "POST", body, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to cancel order: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if code, ok := result["code"].(string); ok && code != "SUCCESS" {
		return nil, fmt.Errorf("request failed with code: %s", code)
	}

	return result, nil
}

// GetActiveOrders gets active orders with pagination and filters
func (c *Client) GetActiveOrders(ctx context.Context, params *GetActiveOrderParams) (*ResultPageDataOrder, error) {
	url := fmt.Sprintf("%s/api/v2/private/order/getActiveOrderPage", c.c.GetBaseURL())
	queryParams := map[string]string{
		"accountId": strconv.FormatInt(c.c.GetAccountID(), 10),
	}

	if params.Size != "" {
		queryParams["size"] = params.Size
	}
	if params.OffsetData != "" {
		queryParams["offsetData"] = params.OffsetData
	}

	if len(params.FilterCoinIdList) > 0 {
		queryParams["filterCoinIdList"] = strings.Join(params.FilterCoinIdList, ",")
	}
	if len(params.FilterContractIdList) > 0 {
		queryParams["filterContractIdList"] = strings.Join(params.FilterContractIdList, ",")
	}
	if len(params.FilterTypeList) > 0 {
		queryParams["filterTypeList"] = strings.Join(params.FilterTypeList, ",")
	}
	if len(params.FilterStatusList) > 0 {
		queryParams["filterStatusList"] = strings.Join(params.FilterStatusList, ",")
	}
	if value := joinOptionalBoolFilter(params.FilterIsLiquidate); value != "" {
		queryParams["filterIsLiquidateList"] = value
	}
	if value := joinOptionalBoolFilter(params.FilterIsDeleverage); value != "" {
		queryParams["filterIsDeleverageList"] = value
	}
	if value := joinOptionalBoolFilter(params.FilterIsPositionTpsl); value != "" {
		queryParams["filterIsPositionTpslList"] = value
	}
	if params.FilterStartCreatedTimeInclusive > 0 {
		queryParams["filterStartCreatedTimeInclusive"] = strconv.FormatUint(params.FilterStartCreatedTimeInclusive, 10)
	}
	if params.FilterEndCreatedTimeExclusive > 0 {
		queryParams["filterEndCreatedTimeExclusive"] = strconv.FormatUint(params.FilterEndCreatedTimeExclusive, 10)
	}

	resp, err := c.c.HttpRequest(url, "GET", nil, queryParams)
	if err != nil {
		return nil, fmt.Errorf("failed to get active orders: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var result ResultPageDataOrder
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if result.Code != "SUCCESS" {
		return nil, fmt.Errorf("request failed with code: %s", result.Code)
	}
	if result.Data != nil {
		c.cacheOrders(result.Data.DataList)
	}

	return &result, nil
}

// GetHistoryOrderPage gets historical orders with pagination and filters.
func (c *Client) GetHistoryOrderPage(ctx context.Context, params *GetHistoryOrderParams) (*ResultPageDataOrder, error) {
	url := fmt.Sprintf("%s/api/v2/private/order/getHistoryOrderPage", c.c.GetBaseURL())
	queryParams := map[string]string{
		"accountId": strconv.FormatInt(c.c.GetAccountID(), 10),
	}

	if params != nil {
		if params.Size != "" {
			queryParams["size"] = params.Size
		}
		if params.OffsetData != "" {
			queryParams["offsetData"] = params.OffsetData
		}

		if len(params.FilterCoinIdList) > 0 {
			queryParams["filterCoinIdList"] = strings.Join(params.FilterCoinIdList, ",")
		}
		if len(params.FilterContractIdList) > 0 {
			queryParams["filterContractIdList"] = strings.Join(params.FilterContractIdList, ",")
		}
		if len(params.FilterTypeList) > 0 {
			queryParams["filterTypeList"] = strings.Join(params.FilterTypeList, ",")
		}
		if len(params.FilterStatusList) > 0 {
			queryParams["filterStatusList"] = strings.Join(params.FilterStatusList, ",")
		}
		if value := joinOptionalBoolFilter(params.FilterIsLiquidate); value != "" {
			queryParams["filterIsLiquidateList"] = value
		}
		if value := joinOptionalBoolFilter(params.FilterIsDeleverage); value != "" {
			queryParams["filterIsDeleverageList"] = value
		}
		if value := joinOptionalBoolFilter(params.FilterIsPositionTpsl); value != "" {
			queryParams["filterIsPositionTpslList"] = value
		}
		if params.FilterStartCreatedTimeInclusive > 0 {
			queryParams["filterStartCreatedTimeInclusive"] = strconv.FormatUint(params.FilterStartCreatedTimeInclusive, 10)
		}
		if params.FilterEndCreatedTimeExclusive > 0 {
			queryParams["filterEndCreatedTimeExclusive"] = strconv.FormatUint(params.FilterEndCreatedTimeExclusive, 10)
		}
	}

	resp, err := c.c.HttpRequest(url, "GET", nil, queryParams)
	if err != nil {
		return nil, fmt.Errorf("failed to get history orders: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var result ResultPageDataOrder
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if result.Code != "SUCCESS" {
		return nil, fmt.Errorf("request failed with code: %s", result.Code)
	}
	if result.Data != nil {
		c.cacheOrders(result.Data.DataList)
	}

	return &result, nil
}

// GetOrderFillTransactions gets order fill transactions with pagination and filters
func (c *Client) GetOrderFillTransactions(ctx context.Context, params *OrderFillTransactionParams) (*ResultPageDataOrderFillTransaction, error) {
	url := fmt.Sprintf("%s/api/v2/private/order/getHistoryOrderFillTransactionPage", c.c.GetBaseURL())
	queryParams := map[string]string{
		"accountId": strconv.FormatInt(c.c.GetAccountID(), 10),
	}

	if params.Size != "" {
		queryParams["size"] = params.Size
	}
	if params.OffsetData != "" {
		queryParams["offsetData"] = params.OffsetData
	}

	if len(params.FilterCoinIdList) > 0 {
		queryParams["filterCoinIdList"] = strings.Join(params.FilterCoinIdList, ",")
	}
	if len(params.FilterContractIdList) > 0 {
		queryParams["filterContractIdList"] = strings.Join(params.FilterContractIdList, ",")
	}
	if len(params.FilterOrderIdList) > 0 {
		queryParams["filterOrderIdList"] = strings.Join(params.FilterOrderIdList, ",")
	}
	if value := joinOptionalBoolFilter(params.FilterIsLiquidate); value != "" {
		queryParams["filterIsLiquidateList"] = value
	}
	if value := joinOptionalBoolFilter(params.FilterIsDeleverage); value != "" {
		queryParams["filterIsDeleverageList"] = value
	}
	if value := joinOptionalBoolFilter(params.FilterIsPositionTpsl); value != "" {
		queryParams["filterIsPositionTpslList"] = value
	}
	if params.FilterStartCreatedTimeInclusive > 0 {
		queryParams["filterStartCreatedTimeInclusive"] = strconv.FormatUint(params.FilterStartCreatedTimeInclusive, 10)
	}
	if params.FilterEndCreatedTimeExclusive > 0 {
		queryParams["filterEndCreatedTimeExclusive"] = strconv.FormatUint(params.FilterEndCreatedTimeExclusive, 10)
	}

	resp, err := c.c.HttpRequest(url, "GET", nil, queryParams)
	if err != nil {
		return nil, fmt.Errorf("failed to get order fill transactions: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var result ResultPageDataOrderFillTransaction
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if result.Code != "SUCCESS" {
		return nil, fmt.Errorf("request failed with code: %s", result.Code)
	}

	return &result, nil
}

// GetOrdersByID retrieves orders by their order IDs
func (c *Client) GetOrdersByID(ctx context.Context, orderIDs []string) (*ResultListOrder, error) {
	if len(orderIDs) == 0 {
		return nil, fmt.Errorf("order IDs must not be empty")
	}

	url := fmt.Sprintf("%s/api/v2/private/order/getOrderById", c.c.GetBaseURL())
	queryParams := map[string]string{
		"accountId":   strconv.FormatInt(c.c.GetAccountID(), 10),
		"orderIdList": strings.Join(orderIDs, ","),
	}

	resp, err := c.c.HttpRequest(url, "GET", nil, queryParams)
	if err != nil {
		return nil, fmt.Errorf("failed to get orders by id: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var result ResultListOrder
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if result.Code != "SUCCESS" {
		return nil, fmt.Errorf("request failed with code: %s", result.Code)
	}
	c.cacheOrders(result.Data)

	return &result, nil
}

// GetOrdersByClientOrderID retrieves orders by their client order IDs
func (c *Client) GetOrdersByClientOrderID(ctx context.Context, clientOrderIDs []string) (*ResultListOrder, error) {
	if len(clientOrderIDs) == 0 {
		return nil, fmt.Errorf("client order IDs must not be empty")
	}

	url := fmt.Sprintf("%s/api/v2/private/order/getOrderByClientOrderId", c.c.GetBaseURL())
	queryParams := map[string]string{
		"accountId":         strconv.FormatInt(c.c.GetAccountID(), 10),
		"clientOrderIdList": strings.Join(clientOrderIDs, ","),
	}

	resp, err := c.c.HttpRequest(url, "GET", nil, queryParams)
	if err != nil {
		return nil, fmt.Errorf("failed to get orders by client order id: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var result ResultListOrder
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if result.Code != "SUCCESS" {
		return nil, fmt.Errorf("request failed with code: %s", result.Code)
	}
	c.cacheOrders(result.Data)

	return &result, nil
}

// GetMaxOrderSize gets the maximum order size for a given contract and price
func (c *Client) GetMaxOrderSize(ctx context.Context, contractID string, price decimal.Decimal) (*ResultGetMaxCreateOrderSize, error) {
	url := fmt.Sprintf("%s/api/v2/private/order/getMaxCreateOrderSize", c.c.GetBaseURL())
	queryParams := map[string]interface{}{
		"accountId":  strconv.FormatInt(c.c.GetAccountID(), 10),
		"contractId": contractID,
		"price":      price.String(),
	}

	resp, err := c.c.HttpRequest(url, "POST", queryParams, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get max order size: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var result ResultGetMaxCreateOrderSize
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if result.Code != "SUCCESS" {
		return nil, fmt.Errorf("request failed with code: %v", result)
	}

	return &result, nil
}
