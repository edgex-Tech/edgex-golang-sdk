package order

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/edgex-Tech/edgex-golang-sdk/v2/sdk/internal"
	metadatapkg "github.com/edgex-Tech/edgex-golang-sdk/v2/sdk/metadata"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetActiveOrdersUsesListBooleanFilters(t *testing.T) {
	var gotPath string
	var gotMethod string
	var gotParams map[string]string

	mockCli := newMockClient(42, "", "https://example.com", func(urlStr, method string, data map[string]interface{}, params map[string]string) (*http.Response, error) {
		gotMethod = method
		gotParams = params
		req, _ := http.NewRequest(method, urlStr, nil)
		gotPath = req.URL.Path
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"code":"SUCCESS","data":{"dataList":[]}}`)),
			Header:     make(http.Header),
		}, nil
	})

	client := NewClient(mockCli)
	_, err := client.GetActiveOrders(context.Background(), &GetActiveOrderParams{
		PaginationParams: PaginationParams{Size: "10"},
		OrderFilterParams: OrderFilterParams{
			FilterIsLiquidate:    boolPtr(true),
			FilterIsDeleverage:   boolPtr(false),
			FilterIsPositionTpsl: boolPtr(true),
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "GET", gotMethod)
	assert.Equal(t, "/api/v2/private/order/getActiveOrderPage", gotPath)
	assert.Equal(t, "true", gotParams["filterIsLiquidateList"])
	assert.Equal(t, "false", gotParams["filterIsDeleverageList"])
	assert.Equal(t, "true", gotParams["filterIsPositionTpslList"])
	assert.NotContains(t, gotParams, "filterIsLiquidate")
	assert.NotContains(t, gotParams, "filterIsDeleverage")
	assert.NotContains(t, gotParams, "filterIsPositionTpsl")
}

func TestGetOrderFillTransactionsUsesListBooleanFilters(t *testing.T) {
	var gotParams map[string]string

	mockCli := newMockClient(42, "", "https://example.com", func(urlStr, method string, data map[string]interface{}, params map[string]string) (*http.Response, error) {
		gotParams = params
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"code":"SUCCESS","data":{"dataList":[]}}`)),
			Header:     make(http.Header),
		}, nil
	})

	client := NewClient(mockCli)
	_, err := client.GetOrderFillTransactions(context.Background(), &OrderFillTransactionParams{
		PaginationParams: PaginationParams{Size: "10"},
		OrderFilterParams: OrderFilterParams{
			FilterIsLiquidate:    boolPtr(true),
			FilterIsDeleverage:   boolPtr(false),
			FilterIsPositionTpsl: boolPtr(true),
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "true", gotParams["filterIsLiquidateList"])
	assert.Equal(t, "false", gotParams["filterIsDeleverageList"])
	assert.Equal(t, "true", gotParams["filterIsPositionTpslList"])
	assert.NotContains(t, gotParams, "filterIsLiquidate")
	assert.NotContains(t, gotParams, "filterIsDeleverage")
	assert.NotContains(t, gotParams, "filterIsPositionTpsl")
}

func TestGetHistoryOrderPageUsesListBooleanFilters(t *testing.T) {
	var gotPath string
	var gotMethod string
	var gotParams map[string]string

	mockCli := newMockClient(42, "", "https://example.com", func(urlStr, method string, data map[string]interface{}, params map[string]string) (*http.Response, error) {
		gotMethod = method
		gotParams = params
		req, _ := http.NewRequest(method, urlStr, nil)
		gotPath = req.URL.Path
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"code":"SUCCESS","data":{"dataList":[],"nextPageOffsetData":""}}`)),
			Header:     make(http.Header),
		}, nil
	})

	client := NewClient(mockCli)
	_, err := client.GetHistoryOrderPage(context.Background(), &GetHistoryOrderParams{
		PaginationParams: PaginationParams{
			Size:       "10",
			OffsetData: "offset-1",
		},
		OrderFilterParams: OrderFilterParams{
			FilterCoinIdList:     []string{"1000"},
			FilterContractIdList: []string{"10000001"},
			FilterTypeList:       []string{"LIMIT"},
			FilterStatusList:     []string{"FILLED"},
			FilterIsLiquidate:    boolPtr(true),
			FilterIsDeleverage:   boolPtr(false),
			FilterIsPositionTpsl: boolPtr(true),
		},
		FilterStartCreatedTimeInclusive: 100,
		FilterEndCreatedTimeExclusive:   200,
	})
	require.NoError(t, err)
	assert.Equal(t, "GET", gotMethod)
	assert.Equal(t, "/api/v2/private/order/getHistoryOrderPage", gotPath)
	assert.Equal(t, "42", gotParams["accountId"])
	assert.Equal(t, "10", gotParams["size"])
	assert.Equal(t, "offset-1", gotParams["offsetData"])
	assert.Equal(t, "1000", gotParams["filterCoinIdList"])
	assert.Equal(t, "10000001", gotParams["filterContractIdList"])
	assert.Equal(t, "LIMIT", gotParams["filterTypeList"])
	assert.Equal(t, "FILLED", gotParams["filterStatusList"])
	assert.Equal(t, "true", gotParams["filterIsLiquidateList"])
	assert.Equal(t, "false", gotParams["filterIsDeleverageList"])
	assert.Equal(t, "true", gotParams["filterIsPositionTpslList"])
	assert.Equal(t, "100", gotParams["filterStartCreatedTimeInclusive"])
	assert.Equal(t, "200", gotParams["filterEndCreatedTimeExclusive"])
	assert.NotContains(t, gotParams, "filterIsLiquidate")
	assert.NotContains(t, gotParams, "filterIsDeleverage")
	assert.NotContains(t, gotParams, "filterIsPositionTpsl")
}

func boolPtr(v bool) *bool {
	return &v
}

func TestCreateOrderV2UsesEIP712Signature(t *testing.T) {
	var gotPath string
	var gotBody map[string]interface{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		defer r.Body.Close()
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"SUCCESS","data":{"orderId":"123"}}`))
	}))
	defer srv.Close()

	mockCli := newMockClient(42, "0x59c6995e998f97a5a0044966f0945380f7d7f4fbcbe8f85f8f19853f51e7f7b4", srv.URL, func(urlStr, method string, data map[string]interface{}, params map[string]string) (*http.Response, error) {
		payload, _ := json.Marshal(data)
		req, _ := http.NewRequest(method, urlStr, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		return srv.Client().Do(req)
	})

	client := NewClient(mockCli)

	clientOrderID := "order-v2-fixed-id"
	expireTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	res, err := client.CreateOrder(context.Background(), &CreateOrderParams{
		ContractId:    "10000001",
		Price:         "2000",
		Size:          "0.1",
		Type:          OrderTypeLimit,
		Side:          OrderSideBuy,
		TimeInForce:   string(TimeInForce_GOOD_TIL_CANCEL),
		ClientOrderId: &clientOrderID,
		ExpireTime:    expireTime,
	}, &metadatapkg.MetaData{
		Global: &metadatapkg.Global{
			NativeChainId:   "42161",
			ContractAddress: "0x0000000000000000000000000000000000000001",
		},
		CoinList: []metadatapkg.Coin{
			{CoinId: "2", Resolution: "1000000"},
		},
		ContractList: []metadatapkg.Contract{
			{
				ContractId:          "10000001",
				QuoteCoinId:         "2",
				Resolution:          "1000000000",
				DefaultTakerFeeRate: "0.0005",
				DefaultMakerFeeRate: "0.0002",
			},
		},
	}, decimal.RequireFromString("2000"))
	require.NoError(t, err)
	require.NotNil(t, res)
	require.NotNil(t, res.Data)
	assert.Equal(t, "/api/v2/private/order/createOrder", gotPath)

	assert.Equal(t, "order-v2-fixed-id", gotBody["clientOrderId"])
	assert.Equal(t, strconv.FormatInt(internal.CalcNonce(clientOrderID), 10), gotBody["l2Nonce"])
	assert.Equal(t, "200", gotBody["l2Value"])
	assert.Equal(t, "1", gotBody["l2LimitFee"])
	assert.Equal(t, strconv.FormatInt(expireTime.UnixMilli(), 10), gotBody["expireTime"])
	assert.Equal(t, strconv.FormatInt(expireTime.UnixMilli()+8*24*60*60*1000, 10), gotBody["l2ExpireTime"])

	l2Signature, ok := gotBody["l2Signature"].(string)
	require.True(t, ok)
	assert.True(t, strings.HasPrefix(l2Signature, "0x"))
	assert.Len(t, l2Signature, 132)
}

func TestCreateOrderV2RequiresTradingPrivateKey(t *testing.T) {
	mockCli := newMockClient(42, "", "http://127.0.0.1", nil)

	client := NewClient(mockCli)
	_, err := client.CreateOrder(context.Background(), &CreateOrderParams{
		ContractId: "10000001",
		Price:      "2000",
		Size:       "0.1",
		Type:       OrderTypeLimit,
		Side:       OrderSideBuy,
	}, &metadatapkg.MetaData{
		Global: &metadatapkg.Global{
			NativeChainId:   "42161",
			ContractAddress: "0x0000000000000000000000000000000000000001",
		},
		CoinList: []metadatapkg.Coin{
			{CoinId: "2", Resolution: "1000000"},
		},
		ContractList: []metadatapkg.Contract{
			{
				ContractId:          "10000001",
				QuoteCoinId:         "2",
				Resolution:          "1000000000",
				DefaultTakerFeeRate: "0.0005",
				DefaultMakerFeeRate: "0.0002",
			},
		},
	}, decimal.RequireFromString("2000"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "trading private key is required")
}

func TestParseResolutionDecimalSupportsHexAndFallback(t *testing.T) {
	res, err := parseResolutionDecimal("0xf4240", "")
	require.NoError(t, err)
	assert.Equal(t, "1000000", res.String())

	res, err = parseResolutionDecimal("bad-resolution", "1000000000")
	require.NoError(t, err)
	assert.Equal(t, "1000000000", res.String())
}

func testAmendmentMetaData() *metadatapkg.MetaData {
	return &metadatapkg.MetaData{
		Global: &metadatapkg.Global{
			NativeChainId:        "42161",
			ContractAddress:      "0x0000000000000000000000000000000000000001",
			ChasePriceBoundRatio: "0.05",
		},
		CoinList: []metadatapkg.Coin{
			{CoinId: "2", Resolution: "1000000"},
		},
		ContractList: []metadatapkg.Contract{
			{
				ContractId:  "10000001",
				QuoteCoinId: "2",
				Resolution:  "1000",
				TickSize:    "0.1",
			},
		},
	}
}

func TestAmendOrderSignsAndPostsRequest(t *testing.T) {
	var gotPath string
	var gotBody map[string]interface{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		defer r.Body.Close()
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"SUCCESS","data":{"orderId":"2002","clientRequestId":"amend-1","type":"AMEND","status":"PENDING"}}`))
	}))
	defer srv.Close()

	privKey := "0x59c6995e998f97a5a0044966f0945380f7d7f4fbcbe8f85f8f19853f51e7f7b4"
	mockCli := newMockClient(12345, privKey, srv.URL, func(urlStr, method string, data map[string]interface{}, params map[string]string) (*http.Response, error) {
		payload, _ := json.Marshal(data)
		req, _ := http.NewRequest(method, urlStr, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		return srv.Client().Do(req)
	})

	client := NewClient(mockCli)
	orderHash := "0x" + strings.Repeat("ab", 32)

	res, err := client.AmendOrder(context.Background(), &AmendOrderParams{
		ContractId:       "10000001",
		OrderId:          "2002",
		Price:            "101.50",
		Size:             "3.25",
		TriggerPrice:     "99.00",
		TriggerPriceType: string(TriggerPriceType_ORACLE_PRICE),
		ClientRequestId:  "amend-1",
		L2ExpireTime:     1893456000000,
		L2OrderHash:      orderHash,
	}, testAmendmentMetaData())
	require.NoError(t, err)
	require.NotNil(t, res)
	require.NotNil(t, res.Data)
	assert.Equal(t, "/api/v2/private/order/amendOrder", gotPath)
	assert.Equal(t, "12345", gotBody["accountId"])
	assert.Equal(t, "2002", gotBody["orderId"])
	assert.Equal(t, "amend-1", gotBody["clientRequestId"])
	assert.Equal(t, "101.50", gotBody["price"])
	assert.Equal(t, "3.25", gotBody["size"])
	assert.Equal(t, "99.00", gotBody["triggerPrice"])
	assert.Equal(t, "ORACLE_PRICE", gotBody["triggerPriceType"])
	assert.Equal(t, orderHash, gotBody["l2OrderHash"])
	assert.Equal(t, strconv.FormatInt(internal.CalcNonce("amend-1"), 10), gotBody["l2Nonce"])
	assert.Equal(t, "1893456000000", gotBody["l2ExpireTime"])
	assert.Equal(t, "0xbe634077aeef961ab8f81ca96ac138b3e5fa9bdd04b1b503dd12f334c6ae191c765558dce54cc0dcc12a76e4de7d32f4ecf1d2d10a6ea8a1c724f4900d7b234b1c", gotBody["l2Signature"])
}

func TestAmendOrderWithoutOrderHashOmitsOptionalFields(t *testing.T) {
	var gotBody map[string]interface{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"SUCCESS","data":{"orderId":"2002","clientRequestId":"amend-2","type":"AMEND","status":"PENDING"}}`))
	}))
	defer srv.Close()

	privKey := "0x59c6995e998f97a5a0044966f0945380f7d7f4fbcbe8f85f8f19853f51e7f7b4"
	mockCli := newMockClient(12345, privKey, srv.URL, func(urlStr, method string, data map[string]interface{}, params map[string]string) (*http.Response, error) {
		payload, _ := json.Marshal(data)
		req, _ := http.NewRequest(method, urlStr, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		return srv.Client().Do(req)
	})

	client := NewClient(mockCli)
	_, err := client.AmendOrder(context.Background(), &AmendOrderParams{
		ContractId:      "10000001",
		OrderId:         "2002",
		Price:           "101.50",
		Size:            "3.25",
		ClientRequestId: "amend-2",
		L2ExpireTime:    1893456000000,
	}, testAmendmentMetaData())
	require.NoError(t, err)
	assert.NotContains(t, gotBody, "l2OrderHash")
	assert.NotContains(t, gotBody, "triggerPrice")
	assert.NotContains(t, gotBody, "triggerPriceType")
	assert.Equal(t, "0x80eca71b209819e64e0a2b52659f6a3cc82941f8df6c968d3ef91e30535e29244a14d3c7dfaefb76c541b3d37def9861379672b8b056160db2ea45abc54726ea1c", gotBody["l2Signature"])
}

func TestChaseOrderSignsAndPostsRequest(t *testing.T) {
	var gotPath string
	var gotBody map[string]interface{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		defer r.Body.Close()
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"SUCCESS","data":{"orderId":"2002","clientRequestId":"chase-1","type":"CHASE","status":"PENDING"}}`))
	}))
	defer srv.Close()

	privKey := "0x59c6995e998f97a5a0044966f0945380f7d7f4fbcbe8f85f8f19853f51e7f7b4"
	mockCli := newMockClient(12345, privKey, srv.URL, func(urlStr, method string, data map[string]interface{}, params map[string]string) (*http.Response, error) {
		payload, _ := json.Marshal(data)
		req, _ := http.NewRequest(method, urlStr, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		return srv.Client().Do(req)
	})

	client := NewClient(mockCli)
	orderHash := "0x" + strings.Repeat("ab", 32)
	res, err := client.ChaseOrder(context.Background(), &ChaseOrderParams{
		ContractId:      "10000001",
		OrderId:         "2002",
		L2PriceBound:    "105.0",
		ClientRequestId: "chase-1",
		L2ExpireTime:    1893456000000,
		L2OrderHash:     orderHash,
	}, testAmendmentMetaData())
	require.NoError(t, err)
	require.NotNil(t, res)
	require.NotNil(t, res.Data)
	assert.Equal(t, "/api/v2/private/order/chaseOrder", gotPath)
	assert.Equal(t, "12345", gotBody["accountId"])
	assert.Equal(t, "2002", gotBody["orderId"])
	assert.Equal(t, "chase-1", gotBody["clientRequestId"])
	assert.Equal(t, "105.0", gotBody["l2PriceBound"])
	assert.Equal(t, orderHash, gotBody["l2OrderHash"])
	assert.Equal(t, "0x9284d7c6c4e140f090d47f995c8301a831703ef1d69bd850a66eb2dfa254f33a729de63cda04afb980941a4db0e6839631eae57b09e006249a1d6dfbf9f794641b", gotBody["l2Signature"])
}

func TestGetOrderAmendmentByClientOrderId(t *testing.T) {
	var gotPath string
	var gotMethod string
	var gotParams map[string]string

	mockCli := newMockClient(42, "", "https://example.com", func(urlStr, method string, data map[string]interface{}, params map[string]string) (*http.Response, error) {
		gotMethod = method
		gotParams = params
		req, _ := http.NewRequest(method, urlStr, nil)
		gotPath = req.URL.Path
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"code":"SUCCESS","data":[{"orderId":"2002","clientRequestId":"amend-1","type":"AMEND","status":"APPLIED","l2OrderHash":"0xabcd"}]}`)),
			Header:     make(http.Header),
		}, nil
	})

	client := NewClient(mockCli)
	res, err := client.GetOrderAmendmentByClientOrderId(context.Background(), []string{"amend-1", "chase-1"})
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Len(t, res.Data, 1)
	assert.Equal(t, "GET", gotMethod)
	assert.Equal(t, "/api/v2/private/order/getOrderAmendmentByClientOrderId", gotPath)
	assert.Equal(t, "42", gotParams["accountId"])
	assert.Equal(t, "amend-1,chase-1", gotParams["clientRequestIdList"])
	assert.Equal(t, "APPLIED", *res.Data[0].Status)
	assert.Equal(t, "0xabcd", *res.Data[0].L2OrderHash)
}

func TestCalculateChasePriceBound(t *testing.T) {
	ratio := decimal.RequireFromString("0.05")
	tick := decimal.RequireFromString("0.1")

	bound, err := CalculateChasePriceBound(OrderSideBuy, decimal.RequireFromString("100.00"), tick, ratio)
	require.NoError(t, err)
	assert.Equal(t, "105", bound)

	bound, err = CalculateChasePriceBound(OrderSideSell, decimal.RequireFromString("100.00"), tick, ratio)
	require.NoError(t, err)
	assert.Equal(t, "95", bound)

	bound, err = CalculateChasePriceBound(OrderSideBuy, decimal.RequireFromString("100.15"), tick, ratio)
	require.NoError(t, err)
	assert.Equal(t, "105.1", bound)

	bound, err = CalculateChasePriceBound(OrderSideSell, decimal.RequireFromString("100.15"), tick, ratio)
	require.NoError(t, err)
	assert.Equal(t, "95.2", bound)
}

func TestCreateOrderCachesLocalOrderHashForAmendAndChase(t *testing.T) {
	var bodies []map[string]interface{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/createOrder") {
			// Even if server returns a bogus orderHash, SDK must keep its locally computed EIP-712 digest.
			_, _ = w.Write([]byte(`{"code":"SUCCESS","data":{"orderId":"3003","orderHash":"0x` + strings.Repeat("ef", 32) + `"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":"SUCCESS","data":{"orderId":"3003","status":"AMENDMENT_ACCEPTED"}}`))
	}))
	defer srv.Close()

	privKey := "0x59c6995e998f97a5a0044966f0945380f7d7f4fbcbe8f85f8f19853f51e7f7b4"
	mockCli := newMockClient(12345, privKey, srv.URL, func(urlStr, method string, data map[string]interface{}, params map[string]string) (*http.Response, error) {
		payload, _ := json.Marshal(data)
		req, _ := http.NewRequest(method, urlStr, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		return srv.Client().Do(req)
	})

	client := NewClient(mockCli)
	meta := testAmendmentMetaData()
	meta.ContractList[0].DefaultTakerFeeRate = "0.0005"
	meta.ContractList[0].DefaultMakerFeeRate = "0.0002"

	clientOrderID := "co-3003"
	_, err := client.CreateOrder(context.Background(), &CreateOrderParams{
		ContractId:    "10000001",
		Price:         "100.00",
		Size:          "1.0",
		Type:          OrderTypeLimit,
		Side:          OrderSideBuy,
		ClientOrderId: &clientOrderID,
	}, meta, decimal.RequireFromString("100.00"))
	require.NoError(t, err)

	_, err = client.AmendOrder(context.Background(), &AmendOrderParams{
		ContractId:      "10000001",
		OrderId:         "3003",
		Price:           "101.00",
		Size:            "1.0",
		ClientRequestId: "amend-cached-1",
		L2ExpireTime:    1893456000000,
	}, meta)
	require.NoError(t, err)

	_, err = client.ChaseOrder(context.Background(), &ChaseOrderParams{
		ContractId:      "10000001",
		OrderId:         "3003",
		L2PriceBound:    "105.00",
		ClientRequestId: "chase-cached-1",
		L2ExpireTime:    1893456000000,
	}, meta)
	require.NoError(t, err)

	require.Len(t, bodies, 3)
	amendHash, ok := bodies[1]["l2OrderHash"].(string)
	require.True(t, ok)
	assert.True(t, strings.HasPrefix(amendHash, "0x"))
	assert.Len(t, amendHash, 66)
	assert.NotEqual(t, "0x"+strings.Repeat("ef", 32), amendHash)
	assert.Equal(t, amendHash, bodies[2]["l2OrderHash"])
}

func buildSignedOrderFixture(
	t *testing.T,
	accountID int64,
	privKey string,
	meta *metadatapkg.MetaData,
	orderID string,
	price string,
	size string,
) (map[string]interface{}, string) {
	t.Helper()
	var capturedCreate map[string]interface{}
	var capturedAmend map[string]interface{}

	helperCli := newMockClient(accountID, privKey, "https://example.com", func(urlStr, method string, data map[string]interface{}, params map[string]string) (*http.Response, error) {
		if strings.Contains(urlStr, "/createOrder") {
			capturedCreate = data
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"code":"SUCCESS","data":{"orderId":"` + orderID + `"}}`)),
				Header:     make(http.Header),
			}, nil
		}
		capturedAmend = data
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"code":"SUCCESS","data":{"orderId":"` + orderID + `","status":"AMENDMENT_ACCEPTED"}}`)),
			Header:     make(http.Header),
		}, nil
	})
	hc := NewClient(helperCli)
	coID := "co-" + orderID
	_, err := hc.CreateOrder(context.Background(), &CreateOrderParams{
		ContractId:    "10000001",
		Price:         price,
		Size:          size,
		Type:          OrderTypeLimit,
		Side:          OrderSideBuy,
		ClientOrderId: &coID,
	}, meta, decimal.RequireFromString(price))
	require.NoError(t, err)

	_, err = hc.AmendOrder(context.Background(), &AmendOrderParams{
		ContractId: "10000001",
		OrderId:    orderID,
		Price:      price,
		Size:       size,
	}, meta)
	require.NoError(t, err)

	sigHex := strings.TrimPrefix(capturedCreate["l2Signature"].(string), "0x")
	signerAddr, err := internal.DeriveAddressFromPrivateKey(privKey)
	require.NoError(t, err)
	trueHash := capturedAmend["l2OrderHash"].(string)

	orderJSON := map[string]interface{}{
		"id":            orderID,
		"accountId":     strconv.FormatInt(accountID, 10),
		"contractId":    "10000001",
		"side":          OrderSideBuy,
		"type":          string(OrderTypeLimit),
		"price":         price,
		"size":          size,
		"clientOrderId": coID,
		"expireTime":    capturedCreate["expireTime"],
		"l2Nonce":       capturedCreate["l2Nonce"],
		"l2ExpireTime":  capturedCreate["l2ExpireTime"],
		"l2Value":       capturedCreate["l2Value"],
		"l2Size":        capturedCreate["l2Size"],
		"l2LimitFee":    capturedCreate["l2LimitFee"],
		"signer":        signerAddr,
		"l2Signature": map[string]interface{}{
			"r": "0x" + sigHex[:64],
			"s": "0x" + sigHex[64:128],
			"v": "0x" + sigHex[128:130],
		},
		// Server returns a tampered orderHash that must NEVER be trusted.
		"orderHash": "0x" + strings.Repeat("42", 32),
	}
	return orderJSON, trueHash
}

func TestGetOrdersByIDVerifiesOrderHashZeroTrustAndInitialL2(t *testing.T) {
	primaryPrivKey := "0x59c6995e998f97a5a0044966f0945380f7d7f4fbcbe8f85f8f19853f51e7f7b4"
	secondaryPrivKey := "0x5de4111afa1a4b94908f83103eb1f1706367c2e68ca870fc3fb9a804cdab365a"
	evilPrivKey := "0x7c852118294e51e653712a81e05800f419141751be58f605c371e15141b007a6"

	meta := testAmendmentMetaData()
	meta.ContractList[0].DefaultTakerFeeRate = "0.0005"
	meta.ContractList[0].DefaultMakerFeeRate = "0.0002"

	// 1) Amended order signed by secondary authorized API signer: current l2_* was rewritten,
	//    initialL2 preserves creation terms, and server's orderHash is bogus.
	orderMap, trueHash := buildSignedOrderFixture(t, 12345, secondaryPrivKey, meta, "4004", "100.00", "1.0")
	orderMap["initialL2"] = map[string]interface{}{
		"l2Value":    orderMap["l2Value"],
		"l2Size":     orderMap["l2Size"],
		"l2LimitFee": orderMap["l2LimitFee"],
	}
	orderMap["price"] = "101.50"
	orderMap["size"] = "2.5"
	orderMap["l2Value"] = "253.75"
	orderMap["l2Size"] = "2.5"
	orderMap["l2LimitFee"] = "1"

	evilOrderMap, _ := buildSignedOrderFixture(t, 12345, evilPrivKey, meta, "4005", "100.00", "1.0")

	var gotAmendBodies []map[string]interface{}
	mockCli := newMockClient(12345, primaryPrivKey, "https://example.com", func(urlStr, method string, data map[string]interface{}, params map[string]string) (*http.Response, error) {
		if strings.Contains(urlStr, "/getOrderById") {
			respBytes, _ := json.Marshal(map[string]interface{}{
				"code": "SUCCESS",
				"data": []interface{}{orderMap, evilOrderMap},
			})
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(respBytes)),
				Header:     make(http.Header),
			}, nil
		}
		gotAmendBodies = append(gotAmendBodies, data)
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"code":"SUCCESS","data":{"orderId":"4004","status":"AMENDMENT_ACCEPTED"}}`)),
			Header:     make(http.Header),
		}, nil
	})

	secondaryAddr, err := internal.DeriveAddressFromPrivateKey(secondaryPrivKey)
	require.NoError(t, err)

	client := NewClient(mockCli)
	client.SetAuthorizedSigners([]string{secondaryAddr})

	_, err = client.GetOrdersByID(context.Background(), []string{"4004", "4005"})
	require.NoError(t, err)

	// Order 4004: initialL2 + authorized secondary signer -> recovers true creation digest (ignores bogus 0x42..42).
	_, err = client.AmendOrder(context.Background(), &AmendOrderParams{
		OrderId:         "4004",
		Price:           "102.00",
		ClientRequestId: "amend-from-read-1",
		L2ExpireTime:    1893456000000,
	}, meta)
	require.NoError(t, err)
	require.Len(t, gotAmendBodies, 1)
	assert.Equal(t, trueHash, gotAmendBodies[0]["l2OrderHash"])
	assert.Equal(t, "2.5", gotAmendBodies[0]["size"])

	// Order 4005: signed by unauthorized evilPrivKey (even though order.signer == evilAddr) -> MUST reject!
	_, err = client.AmendOrder(context.Background(), &AmendOrderParams{
		OrderId:         "4005",
		Price:           "102.00",
		ClientRequestId: "amend-evil-1",
		L2ExpireTime:    1893456000000,
	}, meta)
	require.NoError(t, err)
	require.Len(t, gotAmendBodies, 2)
	assert.NotContains(t, gotAmendBodies[1], "l2OrderHash")
}

func TestChaseOrderAutoCalculatesPriceBoundFromSideAndBestPrice(t *testing.T) {
	var gotBodies []map[string]interface{}

	mockCli := newMockClient(12345, "0x59c6995e998f97a5a0044966f0945380f7d7f4fbcbe8f85f8f19853f51e7f7b4", "https://example.com", func(urlStr, method string, data map[string]interface{}, params map[string]string) (*http.Response, error) {
		gotBodies = append(gotBodies, data)
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"code":"SUCCESS","data":{"orderId":"2002","type":"CHASE","status":"AMENDMENT_ACCEPTED"}}`)),
			Header:     make(http.Header),
		}, nil
	})

	client := NewClient(mockCli)
	meta := testAmendmentMetaData()

	_, err := client.ChaseOrder(context.Background(), &ChaseOrderParams{
		ContractId:      "10000001",
		OrderId:         "2002",
		Side:            OrderSideBuy,
		BestPrice:       "100.15",
		ClientRequestId: "chase-auto-buy",
		L2ExpireTime:    1893456000000,
	}, meta)
	require.NoError(t, err)
	require.Len(t, gotBodies, 1)
	assert.Equal(t, "105.1", gotBodies[0]["l2PriceBound"])

	_, err = client.ChaseOrder(context.Background(), &ChaseOrderParams{
		ContractId:      "10000001",
		OrderId:         "2003",
		Side:            OrderSideSell,
		BestPrice:       "100.15",
		PriceBoundRatio: "0.02",
		ClientRequestId: "chase-auto-sell",
		L2ExpireTime:    1893456000000,
	}, meta)
	require.NoError(t, err)
	require.Len(t, gotBodies, 2)
	assert.Equal(t, "98.2", gotBodies[1]["l2PriceBound"])

	_, err = client.ChaseOrder(context.Background(), &ChaseOrderParams{
		ContractId: "10000001",
		OrderId:    "2004",
	}, meta)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "l2PriceBound")
}

func TestPartialAmendAndChaseReuseAndInvalidateCachedState(t *testing.T) {
	var gotBodies []map[string]interface{}

	mockCli := newMockClient(12345, "0x59c6995e998f97a5a0044966f0945380f7d7f4fbcbe8f85f8f19853f51e7f7b4", "https://example.com", func(urlStr, method string, data map[string]interface{}, params map[string]string) (*http.Response, error) {
		gotBodies = append(gotBodies, data)
		if strings.Contains(urlStr, "/createOrder") {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"code":"SUCCESS","data":{"orderId":"6006"}}`)),
				Header:     make(http.Header),
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"code":"SUCCESS","data":{"orderId":"6006","status":"AMENDMENT_ACCEPTED"}}`)),
			Header:     make(http.Header),
		}, nil
	})

	client := NewClient(mockCli)
	meta := testAmendmentMetaData()
	meta.ContractList[0].DefaultTakerFeeRate = "0.0005"
	meta.ContractList[0].DefaultMakerFeeRate = "0.0002"

	coID := "co-6006"
	_, err := client.CreateOrder(context.Background(), &CreateOrderParams{
		ContractId:    "10000001",
		Price:         "100.00",
		Size:          "1.5",
		Type:          OrderTypeLimit,
		Side:          OrderSideBuy,
		ClientOrderId: &coID,
	}, meta, decimal.RequireFromString("100.00"))
	require.NoError(t, err)

	// Price-only amend reuses cached ContractId, Size, and L2OrderHash
	_, err = client.AmendOrder(context.Background(), &AmendOrderParams{
		OrderId: "6006",
		Price:   "101.00",
	}, meta)
	require.NoError(t, err)

	// Size-only amend reuses updated cached Price "101.00"
	_, err = client.AmendOrder(context.Background(), &AmendOrderParams{
		OrderId: "6006",
		Size:    "2.0",
	}, meta)
	require.NoError(t, err)

	// Chase with only OrderId + BestPrice reuses cached ContractId, Side, and L2OrderHash
	_, err = client.ChaseOrder(context.Background(), &ChaseOrderParams{
		OrderId:   "6006",
		BestPrice: "100.15",
	}, meta)
	require.NoError(t, err)

	require.Len(t, gotBodies, 4)
	assert.Equal(t, "101.00", gotBodies[1]["price"])
	assert.Equal(t, "1.5", gotBodies[1]["size"])
	assert.Equal(t, "101.00", gotBodies[2]["price"])
	assert.Equal(t, "2.0", gotBodies[2]["size"])
	assert.Equal(t, gotBodies[1]["l2OrderHash"], gotBodies[2]["l2OrderHash"])
	assert.Equal(t, "105.1", gotBodies[3]["l2PriceBound"])
	assert.Equal(t, gotBodies[1]["l2OrderHash"], gotBodies[3]["l2OrderHash"])

	// Post-chase cached Price is cleared so stale price is not reused
	cached, ok := client.GetCachedOrder("6006")
	require.True(t, ok)
	assert.Equal(t, "", cached.Price)
	assert.Equal(t, "2.0", cached.Size)
}
