package sdk

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/edgex-Tech/edgex-golang-sdk/v2/sdk/metadata"
	"github.com/edgex-Tech/edgex-golang-sdk/v2/sdk/order"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewClient_DefaultMetadataCacheTTL(t *testing.T) {
	client, err := NewClient(&ClientConfig{
		BaseURL:   "https://example.com",
		AccountID: 1,
	})
	require.NoError(t, err)

	require.NotNil(t, client.metadataCacheTTL)
	assert.Equal(t, defaultMetaDataCacheTTL, *client.metadataCacheTTL)
}

func TestNewClient_UsesProvidedMetadataCacheTTL(t *testing.T) {
	customTTL := 5 * time.Minute
	client, err := NewClient(&ClientConfig{
		BaseURL:          "https://example.com",
		AccountID:        1,
		MetaDataCacheTTL: &customTTL,
	})
	require.NoError(t, err)

	require.NotNil(t, client.metadataCacheTTL)
	assert.Equal(t, customTTL, *client.metadataCacheTTL)
}

func TestNewClient_InitializesUnifiedAssetNamespace(t *testing.T) {
	client, err := NewClient(&ClientConfig{
		BaseURL:   "https://example.com",
		AccountID: 1,
	})
	require.NoError(t, err)

	require.NotNil(t, client.UnifiedAsset)
}

func TestCreateConditionalMarketOrderUsesMarketProtectionPrice(t *testing.T) {
	tests := []struct {
		name            string
		orderType       order.OrderType
		side            string
		expectedL2Value string
	}{
		{name: "stop market sell", orderType: order.OrderTypeStopMarket, side: order.OrderSideSell, expectedL2Value: "0.079"},
		{name: "take profit market sell", orderType: order.OrderTypeTakeProfitMarket, side: order.OrderSideSell, expectedL2Value: "0.079"},
		{name: "stop market buy", orderType: order.OrderTypeStopMarket, side: order.OrderSideBuy, expectedL2Value: "1917.33"},
		{name: "take profit market buy", orderType: order.OrderTypeTakeProfitMarket, side: order.OrderSideBuy, expectedL2Value: "1917.33"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotBody map[string]interface{}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/v2/public/quote/getTicker":
					_, _ = w.Write([]byte(`{"code":"SUCCESS","data":[{"oraclePrice":"2.427"}]}`))
				case "/api/v2/private/order/createOrder":
					if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
						t.Errorf("decode order request: %v", err)
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}
					_, _ = w.Write([]byte(`{"code":"SUCCESS","data":{"orderId":"123"}}`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()

			client, err := NewClient(&ClientConfig{
				BaseURL:       srv.URL,
				AccountID:     42,
				SignerPriKey:  "59c6995e998f97a5a0044966f0945380f7d7f4fbcbe8f85f8f19853f51e7f7b4",
				APIKey:        "test-api-key",
				APIPassphrase: "test-passphrase",
				APISecret:     "test-secret",
			})
			require.NoError(t, err)

			client.metadataCache = &metadata.ResultMetaData{Data: &metadata.MetaData{
				Global: &metadata.Global{
					NativeChainId:   "42161",
					ContractAddress: "0x0000000000000000000000000000000000000001",
				},
				CoinList: []metadata.Coin{{CoinId: "2", Resolution: "1000000"}},
				ContractList: []metadata.Contract{{
					ContractId:          "30000043",
					QuoteCoinId:         "2",
					TickSize:            "0.001",
					Resolution:          "100000000",
					DefaultTakerFeeRate: "0.00043",
					DefaultMakerFeeRate: "0.00038",
				}},
			}}
			client.metadataCacheTime = time.Now()

			_, err = client.CreateOrder(context.Background(), &order.CreateOrderParams{
				ContractId:       "30000043",
				Price:            "0",
				Size:             "79",
				Type:             tt.orderType,
				Side:             tt.side,
				TriggerPrice:     "2.481",
				TriggerPriceType: string(order.TriggerPriceType_LAST_PRICE),
				ReduceOnly:       true,
			})
			require.NoError(t, err)

			assert.Equal(t, "0", gotBody["price"])
			assert.Equal(t, "2.481", gotBody["triggerPrice"])
			assert.Equal(t, string(order.TriggerPriceType_LAST_PRICE), gotBody["triggerPriceType"])
			assert.Equal(t, string(order.TimeInForce_IMMEDIATE_OR_CANCEL), gotBody["timeInForce"])
			assert.Equal(t, tt.expectedL2Value, gotBody["l2Value"])
			assert.Equal(t, "79", gotBody["l2Size"])
		})
	}
}

func TestClientAmendAndChaseOneLinersHydrateFromOrderAndDepth(t *testing.T) {
	var paths []string
	var bodies []map[string]interface{}
	var signedOrder map[string]interface{}

	meta := &metadata.MetaData{
		Global: &metadata.Global{
			NativeChainId:        "42161",
			ContractAddress:      "0x0000000000000000000000000000000000000001",
			ChasePriceBoundRatio: "0.05",
		},
		CoinList: []metadata.Coin{{CoinId: "2", Resolution: "1000000"}},
		ContractList: []metadata.Contract{{
			ContractId:          "10000001",
			QuoteCoinId:         "2",
			TickSize:            "0.10",
			Resolution:          "1000",
			DefaultTakerFeeRate: "0.0005",
			DefaultMakerFeeRate: "0.0002",
		}},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/private/order/createOrder":
			var createBody map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&createBody)
			sigHex := strings.TrimPrefix(createBody["l2Signature"].(string), "0x")
			signedOrder = map[string]interface{}{
				"id":           "9009",
				"accountId":    "42",
				"contractId":   "10000001",
				"side":         "BUY",
				"type":         "LIMIT",
				"price":        createBody["price"],
				"size":         createBody["size"],
				"expireTime":   createBody["expireTime"],
				"l2Nonce":      createBody["l2Nonce"],
				"l2ExpireTime": createBody["l2ExpireTime"],
				"l2Value":      createBody["l2Value"],
				"l2Size":       createBody["l2Size"],
				"l2LimitFee":   createBody["l2LimitFee"],
				"l2Signature": map[string]interface{}{
					"r": "0x" + sigHex[:64],
					"s": "0x" + sigHex[64:128],
					"v": "0x" + sigHex[128:130],
				},
				// Spoofed server hash must be ignored in favor of ecrecover-verified digest.
				"orderHash": "0x5555555555555555555555555555555555555555555555555555555555555555",
			}
			_, _ = w.Write([]byte(`{"code":"SUCCESS","data":{"orderId":"9009"}}`))
		case "/api/v2/private/order/getOrderById":
			respBytes, _ := json.Marshal(map[string]interface{}{
				"code": "SUCCESS",
				"data": []interface{}{signedOrder},
			})
			_, _ = w.Write(respBytes)
		case "/api/v2/public/quote/getDepth":
			_, _ = w.Write([]byte(`{"code":"SUCCESS","data":[{"bids":[{"price":"100.15","size":"1"}],"asks":[{"price":"100.25","size":"1"}]}]}`))
		case "/api/v2/private/order/amendOrder", "/api/v2/private/order/chaseOrder":
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			bodies = append(bodies, body)
			_, _ = w.Write([]byte(`{"code":"SUCCESS","data":{"orderId":"9009","status":"AMENDMENT_ACCEPTED"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := &ClientConfig{
		BaseURL:       srv.URL,
		AccountID:     42,
		SignerPriKey:  "59c6995e998f97a5a0044966f0945380f7d7f4fbcbe8f85f8f19853f51e7f7b4",
		APIKey:        "test-api-key",
		APIPassphrase: "test-passphrase",
		APISecret:     "test-secret",
	}

	// Place order via creator client to produce a real EIP-712 signature, then use a fresh cold-cache client.
	creator, err := NewClient(cfg)
	require.NoError(t, err)
	creator.metadataCache = &metadata.ResultMetaData{Data: meta}
	creator.metadataCacheTime = time.Now()
	coID := "co-9009"
	_, err = creator.CreateOrder(context.Background(), &order.CreateOrderParams{
		ContractId:    "10000001",
		Price:         "100.00",
		Size:          "1.2",
		Type:          order.OrderTypeLimit,
		Side:          order.OrderSideBuy,
		ClientOrderId: &coID,
	})
	require.NoError(t, err)
	expectedCached, ok := creator.Order.GetCachedOrder("9009")
	require.True(t, ok)
	expectedHash := expectedCached.OrderHash
	require.NotEmpty(t, expectedHash)
	paths = nil

	client, err := NewClient(cfg)
	require.NoError(t, err)
	client.metadataCache = &metadata.ResultMetaData{Data: meta}
	client.metadataCacheTime = time.Now()

	// 1. Cold-cache price-only amend hydrates once via getOrderById and ecrecover-verifies orderHash
	_, err = client.AmendOrder(context.Background(), &order.AmendOrderParams{
		OrderId: "9009",
		Price:   "101.00",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"/api/v2/private/order/getOrderById", "/api/v2/private/order/amendOrder"}, paths)
	require.Len(t, bodies, 1)
	assert.Equal(t, "101.00", bodies[0]["price"])
	assert.Equal(t, "1.2", bodies[0]["size"])
	assert.Equal(t, expectedHash, bodies[0]["l2OrderHash"])

	// 2. One-line ChaseOrder with only OrderId reuses cached contract/side/hash and fetches live depth
	paths = nil
	_, err = client.ChaseOrder(context.Background(), &order.ChaseOrderParams{
		OrderId: "9009",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"/api/v2/public/quote/getDepth", "/api/v2/private/order/chaseOrder"}, paths)
	require.Len(t, bodies, 2)
	assert.Equal(t, "105.1", bodies[1]["l2PriceBound"])
	assert.Equal(t, expectedHash, bodies[1]["l2OrderHash"])

	// 3. Post-chase size-only amend sees cleared price -> refreshes once via getOrderById
	paths = nil
	_, err = client.AmendOrder(context.Background(), &order.AmendOrderParams{
		OrderId: "9009",
		Size:    "2.0",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"/api/v2/private/order/getOrderById", "/api/v2/private/order/amendOrder"}, paths)
	require.Len(t, bodies, 3)
	assert.Equal(t, "100.00", bodies[2]["price"])
	assert.Equal(t, "2.0", bodies[2]["size"])
	assert.Equal(t, expectedHash, bodies[2]["l2OrderHash"])
}
