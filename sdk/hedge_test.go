package sdk

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/edgex-Tech/edgex-golang-sdk/v2/sdk/account"
	"github.com/edgex-Tech/edgex-golang-sdk/v2/sdk/metadata"
	"github.com/edgex-Tech/edgex-golang-sdk/v2/sdk/order"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testHedgeAPIKey        = "hedge-api-key"
	testHedgeAPIPassphrase = "hedge-passphrase"
	testHedgeAPISecret     = "hedge-secret"
	testHedgeSignerKey     = "59c6995e998f97a5a0044966f0945380f7d7f4fbcbe8f85f8f19853f51e7f7b4"
)

func expectedHMACSignature(secret, timestamp, method, uri, canonicalBody string) string {
	base64Key := base64.StdEncoding.EncodeToString([]byte(secret))
	mac := hmac.New(sha256.New, []byte(base64Key))
	mac.Write([]byte(timestamp + method + uri + canonicalBody))
	return hex.EncodeToString(mac.Sum(nil))
}

func newHedgeTestClient(t *testing.T, baseURL string) *Client {
	t.Helper()
	client, err := NewClient(&ClientConfig{
		BaseURL:       baseURL,
		AccountID:     42,
		SignerPriKey:  testHedgeSignerKey,
		APIKey:        testHedgeAPIKey,
		APIPassphrase: testHedgeAPIPassphrase,
		APISecret:     testHedgeAPISecret,
	})
	require.NoError(t, err)

	client.metadataCache = &metadata.ResultMetaData{Data: &metadata.MetaData{
		Global: &metadata.Global{
			NativeChainId:   "42161",
			ContractAddress: "0x0000000000000000000000000000000000000001",
		},
		CoinList: []metadata.Coin{{CoinId: "2", Resolution: "1000000"}},
		ContractList: []metadata.Contract{{
			ContractId:          "10000001",
			QuoteCoinId:         "2",
			TickSize:            "0.1",
			Resolution:          "1000000000",
			DefaultTakerFeeRate: "0.0005",
			DefaultMakerFeeRate: "0.0002",
		}},
	}}
	client.metadataCacheTime = time.Now()
	return client
}

func TestHedgeMode_GetAndSetPositionMode(t *testing.T) {
	type capturedReq struct {
		method    string
		path      string
		query     string
		body      map[string]interface{}
		timestamp string
		signature string
		apiKey    string
	}
	var got capturedReq

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = capturedReq{
			method:    r.Method,
			path:      r.URL.Path,
			query:     r.URL.RawQuery,
			timestamp: r.Header.Get("X-edgeX-Timestamp"),
			signature: r.Header.Get("X-edgeX-Signature"),
			apiKey:    r.Header.Get("X-edgeX-Api-Key"),
		}
		if r.Method == http.MethodPost {
			defer r.Body.Close()
			require.NoError(t, json.NewDecoder(r.Body).Decode(&got.body))
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/private/account/getPositionMode":
			_, _ = w.Write([]byte(`{"code":"SUCCESS","data":{"positionMode":"HEDGE"}}`))
		case "/api/v2/private/account/setPositionMode":
			_, _ = w.Write([]byte(`{"code":"SUCCESS","data":{"id":"42","userId":"7","ethAddress":"0xabc","positionMode":"HEDGE","status":"NORMAL"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := newHedgeTestClient(t, srv.URL)

	// 1. GetPositionMode
	getResp, err := client.GetPositionMode(context.Background())
	require.NoError(t, err)
	require.NotNil(t, getResp)
	require.NotNil(t, getResp.Data)
	assert.Equal(t, account.PositionModeHedge, getResp.Data.PositionMode)
	assert.Equal(t, http.MethodGet, got.method)
	assert.Equal(t, "/api/v2/private/account/getPositionMode", got.path)
	assert.Equal(t, "accountId=42", got.query)
	assert.Equal(t, testHedgeAPIKey, got.apiKey)
	assert.Equal(
		t,
		expectedHMACSignature(testHedgeAPISecret, got.timestamp, "GET", "/api/v2/private/account/getPositionMode", "accountId=42"),
		got.signature,
	)

	// 2. SetPositionMode (HMAC only, NO L2 signature)
	setResp, err := client.SetPositionMode(context.Background(), &account.SetPositionModeParams{
		PositionMode: account.PositionModeHedge,
	})
	require.NoError(t, err)
	require.NotNil(t, setResp)
	require.NotNil(t, setResp.Data)
	assert.Equal(t, "42", setResp.Data.ID)
	assert.Equal(t, account.PositionModeHedge, setResp.Data.PositionMode)
	assert.Equal(t, http.MethodPost, got.method)
	assert.Equal(t, "/api/v2/private/account/setPositionMode", got.path)
	assert.Equal(t, map[string]interface{}{
		"accountId":    "42",
		"positionMode": "HEDGE",
	}, got.body)
	assert.NotContains(t, got.body, "l2Signature")
	assert.NotContains(t, got.body, "l2Nonce")
	assert.Equal(
		t,
		expectedHMACSignature(testHedgeAPISecret, got.timestamp, "POST", "/api/v2/private/account/setPositionMode", "accountId=42&positionMode=HEDGE"),
		got.signature,
	)

	// 3. Validation errors
	_, err = client.SetPositionMode(context.Background(), nil)
	require.Error(t, err)
	_, err = client.SetPositionMode(context.Background(), &account.SetPositionModeParams{})
	require.Error(t, err)
}

func TestHedgeMode_CreateOrderPositionSideAndL2SignaturePreserved(t *testing.T) {
	var bodies []map[string]interface{}
	var signatures []string
	var timestamps []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		defer r.Body.Close()
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		bodies = append(bodies, body)
		signatures = append(signatures, r.Header.Get("X-edgeX-Signature"))
		timestamps = append(timestamps, r.Header.Get("X-edgeX-Timestamp"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"SUCCESS","data":{"orderId":"999"}}`))
	}))
	defer srv.Close()

	client := newHedgeTestClient(t, srv.URL)
	clientOrderID := "hedge-fixed-order-id"
	expireTime := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	sides := []string{"", order.PositionSideBoth, order.PositionSideLong, order.PositionSideShort}
	for _, side := range sides {
		_, err := client.CreateOrder(context.Background(), &order.CreateOrderParams{
			ContractId:    "10000001",
			Price:         "2000",
			Size:          "0.1",
			Type:          order.OrderTypeLimit,
			Side:          order.OrderSideBuy,
			TimeInForce:   string(order.TimeInForce_GOOD_TIL_CANCEL),
			ClientOrderId: &clientOrderID,
			ExpireTime:    expireTime,
			PositionSide:  side,
		})
		require.NoError(t, err)
	}

	require.Len(t, bodies, 4)

	// Empty positionSide must be omitted from JSON body
	assert.NotContains(t, bodies[0], "positionSide")
	assert.Equal(t, "BOTH", bodies[1]["positionSide"])
	assert.Equal(t, "LONG", bodies[2]["positionSide"])
	assert.Equal(t, "SHORT", bodies[3]["positionSide"])

	// L2 EIP-712 signature must be bit-for-bit identical regardless of positionSide
	baseL2Sig := bodies[0]["l2Signature"]
	require.NotEmpty(t, baseL2Sig)
	for i := 1; i < len(bodies); i++ {
		assert.Equal(t, baseL2Sig, bodies[i]["l2Signature"], "positionSide must not alter L2 EIP-712 signature")
	}

	// Verify HMAC signature for the LONG order matches canonical body including positionSide=LONG
	canonical := client.getValue(bodies[2])
	assert.Contains(t, canonical, "positionSide=LONG")
	assert.Equal(
		t,
		expectedHMACSignature(testHedgeAPISecret, timestamps[2], "POST", "/api/v2/private/order/createOrder", canonical),
		signatures[2],
	)
}

func TestHedgeMode_GetMaxOrderSizeWithPositionSide(t *testing.T) {
	var gotBody map[string]interface{}
	var gotSig string
	var gotTS string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody = nil
		gotSig = r.Header.Get("X-edgeX-Signature")
		gotTS = r.Header.Get("X-edgeX-Timestamp")
		defer r.Body.Close()
		require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"SUCCESS","data":{"maxBuySize":"10.5","maxSellSize":"5.0"}}`))
	}))
	defer srv.Close()

	client := newHedgeTestClient(t, srv.URL)

	// Omitted positionSide
	res, err := client.GetMaxOrderSize(context.Background(), "10000001", decimal.RequireFromString("2500"))
	require.NoError(t, err)
	require.NotNil(t, res.Data)
	assert.Equal(t, "10.5", *res.Data.MaxBuySize)
	assert.NotContains(t, gotBody, "positionSide")
	assert.Equal(
		t,
		expectedHMACSignature(testHedgeAPISecret, gotTS, "POST", "/api/v2/private/order/getMaxCreateOrderSize", "accountId=42&contractId=10000001&price=2500"),
		gotSig,
	)

	// Variadic positionSide
	_, err = client.GetMaxOrderSize(context.Background(), "10000001", decimal.RequireFromString("2500"), order.PositionSideLong)
	require.NoError(t, err)
	assert.Equal(t, "LONG", gotBody["positionSide"])
	assert.Equal(
		t,
		expectedHMACSignature(testHedgeAPISecret, gotTS, "POST", "/api/v2/private/order/getMaxCreateOrderSize", "accountId=42&contractId=10000001&positionSide=LONG&price=2500"),
		gotSig,
	)

	// Explicit params struct
	_, err = client.GetMaxOrderSizeWithParams(context.Background(), &order.GetMaxOrderSizeParams{
		ContractId:   "10000001",
		Price:        decimal.RequireFromString("2500"),
		PositionSide: order.PositionSideShort,
	})
	require.NoError(t, err)
	assert.Equal(t, "SHORT", gotBody["positionSide"])
	assert.Equal(
		t,
		expectedHMACSignature(testHedgeAPISecret, gotTS, "POST", "/api/v2/private/order/getMaxCreateOrderSize", "accountId=42&contractId=10000001&positionSide=SHORT&price=2500"),
		gotSig,
	)
}

func TestHedgeMode_CancelOrderFilterPositionSideList(t *testing.T) {
	var gotPath string
	var gotRawBody []byte
	var gotBody map[string]interface{}
	var gotSig string
	var gotTS string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotSig = r.Header.Get("X-edgeX-Signature")
		gotTS = r.Header.Get("X-edgeX-Timestamp")
		gotBody = nil
		defer r.Body.Close()
		var buf json.RawMessage
		require.NoError(t, json.NewDecoder(r.Body).Decode(&buf))
		gotRawBody = buf
		require.NoError(t, json.Unmarshal(buf, &gotBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"SUCCESS","data":{"orderIdList":[]}}`))
	}))
	defer srv.Close()

	client := newHedgeTestClient(t, srv.URL)

	// 1. ContractId + FilterPositionSideList
	_, err := client.CancelOrder(context.Background(), &order.CancelOrderParams{
		ContractId:             "10000001",
		FilterPositionSideList: []string{order.PositionSideLong, order.PositionSideShort},
	})
	require.NoError(t, err)
	assert.Equal(t, "/api/v2/private/order/cancelAllOrder", gotPath)
	assert.Contains(t, string(gotRawBody), `"filterPositionSideList":["LONG","SHORT"]`)
	assert.Equal(t, []interface{}{"10000001"}, gotBody["filterContractIdList"])
	assert.Equal(t, []interface{}{"LONG", "SHORT"}, gotBody["filterPositionSideList"])
	assert.Equal(
		t,
		expectedHMACSignature(
			testHedgeAPISecret,
			gotTS,
			"POST",
			"/api/v2/private/order/cancelAllOrder",
			"accountId=42&filterContractIdList=10000001&filterPositionSideList=LONG&SHORT",
		),
		gotSig,
	)

	// 2. FilterPositionSideList WITHOUT ContractId (must enter cancelAllOrder, NOT error!)
	_, err = client.CancelOrder(context.Background(), &order.CancelOrderParams{
		FilterPositionSideList: []string{order.PositionSideLong},
	})
	require.NoError(t, err)
	assert.Equal(t, "/api/v2/private/order/cancelAllOrder", gotPath)
	assert.NotContains(t, gotBody, "filterContractIdList")
	assert.Equal(t, []interface{}{"LONG"}, gotBody["filterPositionSideList"])
	assert.Equal(
		t,
		expectedHMACSignature(
			testHedgeAPISecret,
			gotTS,
			"POST",
			"/api/v2/private/order/cancelAllOrder",
			"accountId=42&filterPositionSideList=LONG",
		),
		gotSig,
	)

	// 3. ContractId without FilterPositionSideList (must omit filterPositionSideList)
	_, err = client.CancelOrder(context.Background(), &order.CancelOrderParams{
		ContractId: "10000001",
	})
	require.NoError(t, err)
	assert.Equal(t, "/api/v2/private/order/cancelAllOrder", gotPath)
	assert.NotContains(t, gotBody, "filterPositionSideList")
	assert.Equal(
		t,
		expectedHMACSignature(
			testHedgeAPISecret,
			gotTS,
			"POST",
			"/api/v2/private/order/cancelAllOrder",
			"accountId=42&filterContractIdList=10000001",
		),
		gotSig,
	)

	// 4. Empty params must still error
	_, err = client.CancelOrder(context.Background(), &order.CancelOrderParams{})
	require.Error(t, err)

	// 5. Reflection safeguard in getValue for named slice types
	type customSide string
	assert.Equal(
		t,
		"accountId=42&filterPositionSideList=LONG&SHORT",
		client.getValue(map[string]interface{}{
			"accountId":              "42",
			"filterPositionSideList": []customSide{"LONG", "SHORT"},
		}),
	)
}

func TestHedgeMode_AllSevenGetEndpointsFilterPositionSideList(t *testing.T) {
	var gotPath string
	var gotQuery map[string]string
	var gotSig string
	var gotTS string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotSig = r.Header.Get("X-edgeX-Signature")
		gotTS = r.Header.Get("X-edgeX-Timestamp")
		gotQuery = make(map[string]string)
		for k, vals := range r.URL.Query() {
			if len(vals) > 0 {
				gotQuery[k] = vals[0]
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v2/private/account/getPositionByContractId" {
			_, _ = w.Write([]byte(`{"code":"SUCCESS","data":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":"SUCCESS","data":{"dataList":[]}}`))
	}))
	defer srv.Close()

	client := newHedgeTestClient(t, srv.URL)
	ctx := context.Background()
	sides := []string{account.PositionSideLong, account.PositionSideShort}

	cases := []struct {
		name         string
		expectedPath string
		call         func(filterSides []string) error
	}{
		{
			name:         "GetPositionTransactionPage",
			expectedPath: "/api/v2/private/account/getPositionTransactionPage",
			call: func(filterSides []string) error {
				_, err := client.GetPositionTransactionPage(ctx, account.GetPositionTransactionPageParams{
					Size:                   10,
					FilterPositionSideList: filterSides,
				})
				return err
			},
		},
		{
			name:         "GetPositionTermPage",
			expectedPath: "/api/v2/private/account/getPositionTermPage",
			call: func(filterSides []string) error {
				_, err := client.GetPositionTermPage(ctx, account.GetPositionTermPageParams{
					Size:                   10,
					FilterPositionSideList: filterSides,
				})
				return err
			},
		},
		{
			name:         "GetCollateralTransactionPage",
			expectedPath: "/api/v2/private/account/getCollateralTransactionPage",
			call: func(filterSides []string) error {
				_, err := client.GetCollateralTransactionPage(ctx, account.GetCollateralTransactionPageParams{
					Size:                   10,
					FilterPositionSideList: filterSides,
				})
				return err
			},
		},
		{
			name:         "GetPositionByContractID",
			expectedPath: "/api/v2/private/account/getPositionByContractId",
			call: func(filterSides []string) error {
				_, err := client.GetPositionByContractID(ctx, []string{"10000001"}, filterSides...)
				return err
			},
		},
		{
			name:         "GetPositionByContractIDWithParams",
			expectedPath: "/api/v2/private/account/getPositionByContractId",
			call: func(filterSides []string) error {
				_, err := client.GetPositionByContractIDWithParams(ctx, account.GetPositionByContractIDParams{
					ContractIDList:         []string{"10000001"},
					FilterPositionSideList: filterSides,
				})
				return err
			},
		},
		{
			name:         "GetActiveOrders",
			expectedPath: "/api/v2/private/order/getActiveOrderPage",
			call: func(filterSides []string) error {
				_, err := client.GetActiveOrders(ctx, &order.GetActiveOrderParams{
					PaginationParams: order.PaginationParams{Size: "10"},
					OrderFilterParams: order.OrderFilterParams{
						FilterPositionSideList: filterSides,
					},
				})
				return err
			},
		},
		{
			name:         "GetHistoryOrderPage",
			expectedPath: "/api/v2/private/order/getHistoryOrderPage",
			call: func(filterSides []string) error {
				_, err := client.GetHistoryOrderPage(ctx, &order.GetHistoryOrderParams{
					PaginationParams: order.PaginationParams{Size: "10"},
					OrderFilterParams: order.OrderFilterParams{
						FilterPositionSideList: filterSides,
					},
				})
				return err
			},
		},
		{
			name:         "GetOrderFillTransactions",
			expectedPath: "/api/v2/private/order/getHistoryOrderFillTransactionPage",
			call: func(filterSides []string) error {
				_, err := client.GetOrderFillTransactions(ctx, &order.OrderFillTransactionParams{
					PaginationParams: order.PaginationParams{Size: "10"},
					OrderFilterParams: order.OrderFilterParams{
						FilterPositionSideList: filterSides,
					},
				})
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name+"/with_sides", func(t *testing.T) {
			require.NoError(t, tc.call(sides))
			assert.Equal(t, tc.expectedPath, gotPath)
			assert.Equal(t, "LONG,SHORT", gotQuery["filterPositionSideList"])
			canonical := client.buildSortedQueryString(gotQuery)
			assert.Equal(
				t,
				expectedHMACSignature(testHedgeAPISecret, gotTS, "GET", tc.expectedPath, canonical),
				gotSig,
			)
		})

		t.Run(tc.name+"/omitted_when_empty", func(t *testing.T) {
			require.NoError(t, tc.call(nil))
			assert.Equal(t, tc.expectedPath, gotPath)
			assert.NotContains(t, gotQuery, "filterPositionSideList")
			canonical := client.buildSortedQueryString(gotQuery)
			assert.Equal(
				t,
				expectedHMACSignature(testHedgeAPISecret, gotTS, "GET", tc.expectedPath, canonical),
				gotSig,
			)
		})
	}
}

func TestHedgeMode_ResponseJSONUnmarshaling(t *testing.T) {
	// Account + Position + PositionAsset
	var assetResp account.GetAccountAssetResponse
	require.NoError(t, json.Unmarshal([]byte(`{
		"code": "SUCCESS",
		"data": {
			"account": {
				"id": "42",
				"userId": "7",
				"ethAddress": "0xabc",
				"positionMode": "HEDGE"
			},
			"positionList": [
				{
					"contractId": "10000001",
					"openSize": "1.5",
					"longTermCount": 3,
					"shortTermCount": 2,
					"positionSide": "LONG"
				}
			],
			"positionAssetList": [
				{
					"contractId": "10000001",
					"positionValue": "3000",
					"positionSide": "SHORT"
				}
			]
		}
	}`), &assetResp))
	require.NotNil(t, assetResp.Data)
	require.NotNil(t, assetResp.Data.Account)
	assert.Equal(t, account.PositionModeHedge, assetResp.Data.Account.PositionMode)
	require.Len(t, assetResp.Data.PositionList, 1)
	assert.Equal(t, account.PositionSideLong, assetResp.Data.PositionList[0].PositionSide)
	require.NotNil(t, assetResp.Data.PositionList[0].LongTermCount)
	assert.Equal(t, int32(3), *assetResp.Data.PositionList[0].LongTermCount)
	require.NotNil(t, assetResp.Data.PositionList[0].ShortTermCount)
	assert.Equal(t, int32(2), *assetResp.Data.PositionList[0].ShortTermCount)
	require.Len(t, assetResp.Data.PositionAssetList, 1)
	assert.Equal(t, account.PositionSideShort, assetResp.Data.PositionAssetList[0].PositionSide)

	// PositionTerm
	var termResp account.PageDataPositionTermResponse
	require.NoError(t, json.Unmarshal([]byte(`{
		"code": "SUCCESS",
		"data": {
			"dataList": [
				{
					"contractId": "10000001",
					"termCount": 4,
					"positionSide": "SHORT",
					"lastCloseFillType": "LIQUIDATE_HEDGE"
				}
			]
		}
	}`), &termResp))
	require.Len(t, termResp.Data.DataList, 1)
	term := termResp.Data.DataList[0]
	require.NotNil(t, term.TermCount)
	assert.Equal(t, int32(4), *term.TermCount)
	require.NotNil(t, term.PositionSide)
	assert.Equal(t, account.PositionSideShort, *term.PositionSide)
	require.NotNil(t, term.LastCloseFillType)
	assert.Equal(t, account.FillTypeLiquidateHedge, *term.LastCloseFillType)

	// PositionTransaction
	var posTxResp account.PageDataPositionTransactionResponse
	require.NoError(t, json.Unmarshal([]byte(`{
		"code": "SUCCESS",
		"data": {
			"dataList": [
				{
					"id": "9",
					"contractId": "10000001",
					"positionSide": "SHORT",
					"fillType": "LIQUIDATE_HEDGE",
					"termCount": 4,
					"reverseOpenTermCount": 5
				}
			]
		}
	}`), &posTxResp))
	require.Len(t, posTxResp.Data.DataList, 1)
	posTx := posTxResp.Data.DataList[0]
	require.NotNil(t, posTx.PositionSide)
	assert.Equal(t, account.PositionSideShort, *posTx.PositionSide)
	require.NotNil(t, posTx.FillType)
	assert.Equal(t, account.FillTypeLiquidateHedge, *posTx.FillType)
	require.NotNil(t, posTx.TermCount)
	assert.Equal(t, int32(4), *posTx.TermCount)
	require.NotNil(t, posTx.ReverseOpenTermCount)
	assert.Equal(t, int32(5), *posTx.ReverseOpenTermCount)

	// CollateralTransaction
	var collTxResp account.PageDataCollateralTransactionResponse
	require.NoError(t, json.Unmarshal([]byte(`{
		"code": "SUCCESS",
		"data": {
			"dataList": [
				{
					"id": "10",
					"coinId": "1000",
					"positionSide": "LONG"
				}
			]
		}
	}`), &collTxResp))
	require.Len(t, collTxResp.Data.DataList, 1)
	require.NotNil(t, collTxResp.Data.DataList[0].PositionSide)
	assert.Equal(t, account.PositionSideLong, *collTxResp.Data.DataList[0].PositionSide)

	// Order
	var orderResp order.ResultPageDataOrder
	require.NoError(t, json.Unmarshal([]byte(`{
		"code": "SUCCESS",
		"data": {
			"dataList": [
				{
					"id": "7",
					"contractId": "10000001",
					"side": "SELL",
					"positionSide": "SHORT",
					"fillType": "LIQUIDATE_HEDGE"
				}
			]
		}
	}`), &orderResp))
	require.Len(t, orderResp.Data.DataList, 1)
	ord := orderResp.Data.DataList[0]
	require.NotNil(t, ord.PositionSide)
	assert.Equal(t, order.PositionSideShort, *ord.PositionSide)
	require.NotNil(t, ord.FillType)
	assert.Equal(t, order.FillTypeLiquidateHedge, *ord.FillType)

	// OrderFillTransaction
	var fillResp order.ResultPageDataOrderFillTransaction
	require.NoError(t, json.Unmarshal([]byte(`{
		"code": "SUCCESS",
		"data": {
			"dataList": [
				{
					"id": "8",
					"orderId": "7",
					"side": "BUY",
					"positionSide": "LONG",
					"fillType": "LIQUIDATE_HEDGE"
				}
			]
		}
	}`), &fillResp))
	require.Len(t, fillResp.Data.DataList, 1)
	fill := fillResp.Data.DataList[0]
	require.NotNil(t, fill.PositionSide)
	assert.Equal(t, order.PositionSideLong, *fill.PositionSide)
	require.NotNil(t, fill.FillType)
	assert.Equal(t, order.FillTypeLiquidateHedge, *fill.FillType)

	// GetAccountDeleverageLight (both legacy map and hedge positionLightList)
	var adlResp account.GetAccountDeleverageLightResponse
	require.NoError(t, json.Unmarshal([]byte(`{
		"code": "SUCCESS",
		"data": {
			"positionContractIdToLightNumberMap": {"10000001": 4},
			"positionLightList": [
				{"contractId": "10000001", "positionSide": "LONG", "lightNumber": 4},
				{"contractId": "10000001", "positionSide": "SHORT", "lightNumber": 2}
			]
		}
	}`), &adlResp))
	require.NotNil(t, adlResp.Data)
	assert.Equal(t, int32(4), adlResp.Data.PositionContractIDToLightNumberMap["10000001"])
	require.Len(t, adlResp.Data.PositionLightList, 2)
	assert.Equal(t, account.PositionDeleverageLight{
		ContractID:   "10000001",
		PositionSide: account.PositionSideLong,
		LightNumber:  4,
	}, adlResp.Data.PositionLightList[0])
	assert.Equal(t, account.PositionDeleverageLight{
		ContractID:   "10000001",
		PositionSide: account.PositionSideShort,
		LightNumber:  2,
	}, adlResp.Data.PositionLightList[1])
}
