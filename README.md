# EdgeX Golang SDK (V2)

Official Golang SDK for EdgeX V2 API - A high-performance, production-ready SDK for perpetual trading.

[![Go Version](https://img.shields.io/badge/Go-1.22+-00ADD8?style=flat&logo=go)](https://go.dev/)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

## Branch Status

The `main` branch contains the current EdgeX V2 SDK. The legacy V1 SDK has moved to the `v1` branch and is deprecated. New integrations should use V2.

## 🚀 Features

- ✅ **Current Code-Based V2 Coverage** - account/order/transfer plus unified-asset and CCTP helpers
- 🔐 **EIP-712 Signature** - Ethereum-compatible L2 operation signing
- 🔑 **HMAC-SHA256 Authentication** - Secure HTTP request authentication
- 📡 **Real-time WebSocket** - Public market data + Private account updates
- ⚡ **High Performance** - Metadata caching, connection pooling
- 🛡️ **Production Ready** - Comprehensive error handling and logging
- 📝 **Well Documented** - Full API coverage with examples

## 📦 Installation

```bash
go get github.com/edgex-Tech/edgex-golang-sdk/v2@v2.0.0
```

**Requirements:** Go 1.22 or higher

Recommended for macOS 26 developers:

- Prefer Go 1.24 or newer when running tests locally on macOS 26.
- With Go 1.22.7 on macOS 26, some test binaries may fail at startup with:
  - `dyld: missing LC_UUID load command`

## 📌 Documentation Status

This repository contains historical markdown files in the root directory. For current behavior:

- Code under `sdk/` is the source of truth.
- Local knowledge bases and agent skills are intentionally kept outside this repo by default.
- This README is a summary, not the canonical interface inventory.

## 🎯 Quick Start

### Basic Usage

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/edgex-Tech/edgex-golang-sdk/v2/sdk"
	"github.com/edgex-Tech/edgex-golang-sdk/v2/sdk/account"
	"github.com/edgex-Tech/edgex-golang-sdk/v2/sdk/order"
)

func main() {
	client, err := sdk.NewClient(&sdk.ClientConfig{
		BaseURL:       "https://edgex-prod-v2.edgex.exchange",
		AccountID:     12345,
		APIKey:        "your-api-key",
		APISecret:     "your-api-secret",
		APIPassphrase: "your-passphrase",
		SignerPriKey:  "your-signer-private-key", // For order signing
		WalletPriKey:  "your-wallet-private-key", // For withdraw / transfer signing
	})
	if err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()

	accountAsset, err := client.GetAccountAsset(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Account Asset: %+v\n", accountAsset)

	marginModeResp, err := client.SetMarginMode(ctx, &account.SetMarginModeParams{
		ContractID: "1001",
		MarginMode: "1",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Margin Mode Updated: %+v\n", marginModeResp)

	orderResp, err := client.CreateOrder(ctx, &order.CreateOrderParams{
		ContractId: "1001",
		Side:       "BUY",
		Type:       order.OrderTypeMarket,
		Size:       "0.01",
		Price:      "0",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Order Created: %+v\n", orderResp)
}
```

## 📚 Configuration

### Client Configuration

```go
type ClientConfig struct {
    BaseURL           string
    AccountID         int64
    SignerPriKey      string // EIP-712 signer private key for orders
    WalletPriKey      string // EIP-712 wallet private key for withdraw / transfer
    SignerAddr        string // Optional, auto-derived if empty
    WalletAddr        string // Optional, auto-derived if empty
    AuthorizedSigners []string // Optional, other signer addresses of the account (see "Orders created outside this client")
    APIKey            string // HTTP HMAC API key
    APIPassphrase     string // HTTP HMAC passphrase
    APISecret         string // HTTP HMAC secret
    AuthHeaderKey     string // Optional HTTP auth header prefix, default "edgeX"
    MetaDataCacheTTL  *time.Duration
}
```

### Configuration File (Optional)

Create `.edgex-sdk.yaml` in your project root for optional local customization:

```yaml
# Logging configuration
logging:
  error_log_format: "json"  # "json" or "text"
  enable_request_log: false
  enable_response_log: false
```

**Note:** This file is optional. Use it only when you need local custom headers or verbose logging.

**Mutation test switch:** `EDGEX_ENABLE_MUTATION_TESTS` only enables real order/withdrawal tests when its value is explicitly `true`. `false`, empty, or unset all mean disabled.

## 🔌 API Coverage

Current code-based counts:

| Area | Count |
| --- | ---: |
| Public HTTP | 9 |
| Private HTTP | 33 |
| WebSocket Paths | 2 |
| Total HTTP | 42 |

Module breakdown:

| Module | Count | Notes |
| --- | ---: | --- |
| Metadata | 2 | `GetServerTime`, `GetMetaData` |
| Quote | 5 | Includes `GetMultiContractKLine` |
| Funding | 2 | Accessed via `client.Funding` |
| Account | 15 | Includes `GetPositionOrders`, `UpdateLeverageSetting`, `SetMarginMode` |
| UnifiedAsset | 4 | Unified withdraw, deposit-data, and asset-flow helpers |
| Order | 10 | Includes `AmendOrder`, `ChaseOrder`, `GetOrderAmendmentByClientOrderId` |
| Transfer | 4 | Includes `CreateTransferOut` |
| WebSocket | 2 | Still `/api/v1/.../ws` |

This README keeps the stable summary. Fast-changing details are better maintained in your local workspace knowledge base or in dedicated customer docs.

## 💡 Usage Examples

For current examples, prefer:

- `example/amend_chase/main.go`
- `test/order/`
- `test/integration/`
- `test/ws/`

### Amend and Chase Orders

Active orders can be amended in place (`AmendOrder`) or chased to the current same-side best quote (`ChaseOrder`) with minimal boilerplate. The SDK automatically signs EIP-712 `AmendOrderParams`, caches each order's `ContractId`, `Side`, `Price`, `Size`, and `OrderHash` locally (falling back to `GetOrdersByID` on cache miss), and fetches live top-of-book depth to compute a tick-aligned `L2PriceBound` when omitted.

```go
// 1. Place a resting limit order
orderResp, err := client.CreateOrder(ctx, &order.CreateOrderParams{
	ContractId: "10000002", // ETHUSDT
	Side:       order.OrderSideBuy,
	Type:       order.OrderTypeLimit,
	Price:      "2000.00",
	Size:       "0.10",
})
if err != nil {
	log.Fatal(err)
}
orderID := *orderResp.Data.OrderId

// 2. Price-only amend (auto-reuses cached ContractId, Size, and L2OrderHash)
amendPriceResp, err := client.AmendOrder(ctx, &order.AmendOrderParams{
	OrderId: orderID,
	Price:   "2010.00",
})
if err != nil {
	log.Fatal(err)
}

// 3. Size-only amend (auto-reuses the updated cached Price "2010.00")
amendSizeResp, err := client.AmendOrder(ctx, &order.AmendOrderParams{
	OrderId: orderID,
	Size:    "0.15",
})
if err != nil {
	log.Fatal(err)
}

// 4. One-line chase to the current best bid (for single-RTT execution, also pass ContractId + L2PriceBound or Side + BestPrice,
// plus L2OrderHash if this client did not create the order and has not verified its hash yet)
chaseResp, err := client.ChaseOrder(ctx, &order.ChaseOrderParams{
	OrderId: orderID,
})
if err != nil {
	log.Fatal(err)
}

// 5. Query amendment records using the returned clientRequestId values
amendments, err := client.GetOrderAmendmentByClientOrderId(ctx, []string{
	*amendPriceResp.Data.ClientRequestId,
	*amendSizeResp.Data.ClientRequestId,
	*chaseResp.Data.ClientRequestId,
})
if err != nil {
	log.Fatal(err)
}
fmt.Printf("Amendment records: %+v\n", amendments.Data)
```

#### Orders created outside this client

An amendment or chase signs the order's creation `orderHash`. For orders created by the same client instance, the hash is already cached. For any other order (created on the web, in the app, with another API key, or before a restart), the SDK recomputes the hash from the queried order and accepts it only if the order's signature recovers to an authorized signer. It never uses the `orderHash` returned by the server.

By default, only the client's own trading signer and wallet address (when configured) are authorized. If your orders may be signed by other keys of the account, list their addresses:

```go
client, err := sdk.NewClient(&sdk.ClientConfig{
	// ... other fields ...
	AuthorizedSigners: []string{"0xYourOtherSignerAddress"},
})

// Or update the list later:
client.SetAuthorizedSigners([]string{"0xYourOtherSignerAddress"})
```

- List only addresses you know belong to your account. Do not copy them from an order's `signer` field.
- If the hash cannot be verified, the SDK does not return an error: it signs the amendment in the legacy format, without `orderHash`.
- When the client has neither the hash nor an earlier query result for the order, and `L2OrderHash` is omitted, the SDK first makes one `GetOrdersByID` request, even if all other parameters are given. Pass `L2OrderHash` to avoid it.

Minimal WebSocket example:

```go
wsManager := ws.NewManagerWithConfig("wss://edgex-quote-prod-v2.edgex.exchange", accountID, &ws.ManagerConfig{
    APIKey:        apiKey,
    APIPassphrase: passphrase,
    APISecret:     secret,
})

if err := wsManager.ConnectPublic(ctx); err != nil {
    log.Fatal(err)
}

if err := wsManager.SubscribeMarketTicker("1001", func(message []byte) {
    fmt.Printf("ticker: %s\n", string(message))
}); err != nil {
    log.Fatal(err)
}

if err := wsManager.ConnectPrivate(ctx); err != nil {
    log.Fatal(err)
}

if err := wsManager.OnPrivateMessage("ORDER_UPDATE", func(message []byte) {
    fmt.Printf("order update: %s\n", string(message))
}); err != nil {
    log.Fatal(err)
}
```

## 🧪 Testing

### Environment Variables

This SDK only supports **V2 API with HMAC authentication**.

```bash
# Required: API Configuration
export EDGEX_BASE_URL="https://edgex-prod-v2.edgex.exchange"
export EDGEX_ACCOUNT_ID=12345

# Required: HMAC Authentication
export EDGEX_API_KEY="your-api-key"
export EDGEX_API_SECRET="your-api-secret"
export EDGEX_API_PASSPHRASE="your-passphrase"

# Required: EIP-712 Signing Keys
export EDGEX_SIGNER_PRIVATE_KEY="0x..."  # For order creation
export EDGEX_WALLET_PRIVATE_KEY="0x..."  # For withdrawal creation

# Optional: Explicit addresses (auto-derived if omitted)
export EDGEX_SIGNER_ADDRESS="0x..."
export EDGEX_WALLET_ADDRESS="0x..."

# Optional: WebSocket Configuration
export EDGEX_WS_BASE_URL="wss://edgex-quote-prod-v2.edgex.exchange"

# Optional: Enable Mutation Tests (creates real orders/withdrawals)
export EDGEX_ENABLE_MUTATION_TESTS="false"

# Optional: Custom HTTP auth header prefix
export EDGEX_AUTH_HEADER_KEY="edgeX"
```

### Run Tests

```bash
# Run all tests
go test ./...

# Run specific test suite
go test ./test/order -v

# Run with coverage
go test ./... -cover

# Run only unit tests (skip integration tests)
go test ./... -short
```

macOS 26 note:

```bash
# If Go 1.22.x test binaries fail with:
# dyld: missing LC_UUID load command
go test -ldflags=-linkmode=external ./sdk/...
go test -ldflags=-linkmode=external ./...
```

### Local Replace For SDK Testing

When testing a local SDK checkout together with `official-golang-sdk-test`, keep the SDK module path as:

```go
module github.com/edgex-Tech/edgex-golang-sdk/v2
```

and use a local `replace` in `official-golang-sdk-test/go.mod`:

```go
require github.com/edgex-Tech/edgex-golang-sdk/v2 v2.0.0
replace github.com/edgex-Tech/edgex-golang-sdk/v2 => ../edgex-golang-sdk-pedro
```

### Test Scenarios

The repository includes:
- module-level tests under `test/`
- integration scenarios under `test/integration/`
- websocket tests under `test/ws/`
- request signing and helper tests under `sdk/**/_test.go`

Use your local workspace test guide if you maintain one; this README keeps only the summary.

### Authentication Enhancements

- **EIP-712 Signing**: Ethereum-compatible L2 operation signatures
- **HMAC Authentication**: Secure HTTP request authentication
- **WebSocket HMAC**: Private WebSocket with HMAC authentication

### SDK Enhancements

- **Fixed Header**: Automatic `X-edgeX-Channel: Golang-SDK` header
- **Structured Logging**: JSON-formatted error logs with trace IDs
- **Better Error Handling**: Comprehensive error messages with context

## 🔧 Error Handling

The SDK automatically logs errors in structured JSON format:

```json
{
  "code": 400,
  "traceId": "abc-123-def-456",
  "errorParam": {"contractId": "1001", "price": "50000"},
  "msg": "Invalid parameter: price out of range",
  "requestTime": "2026-03-10T10:00:00Z",
  "responseTime": "2026-03-10T10:00:01Z"
}
```

All API errors include:
- **code**: HTTP status code
- **traceId**: Request trace ID for debugging
- **errorParam**: Request parameters that caused the error
- **msg**: Error message from server
- **requestTime**: When the request was sent
- **responseTime**: When the response was received

## 📖 Documentation

- [API Reference](https://docs.edgex.exchange/api-v2/)
- [WebSocket API](https://docs.edgex.exchange/api-v2/websocket-api/)
- [Authentication Guide](https://docs.edgex.exchange/api-v2/authentication/)
- [EIP-712 Signing](https://docs.edgex.exchange/api-v2/sign/)

## 🤝 Contributing

We welcome contributions! Please follow these steps:

1. Fork the repository
2. Create your feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

### Development Guidelines

- Follow Go best practices and conventions
- Write tests for new features
- Update documentation as needed
- Ensure all tests pass before submitting PR

## 📄 License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

## 🆘 Support

- **Issues**: [GitHub Issues](https://github.com/edgex-Tech/edgex-golang-sdk/issues)
- **Documentation**: [docs.edgex.exchange](https://docs.edgex.exchange)
- **Email**: support@edgex.exchange

## 🔗 Links

- [EdgeX Exchange](https://edgex.exchange)
- [API Documentation](https://docs.edgex.exchange)
- [TypeScript SDK](https://github.com/edgex-Tech/edgex-typescript-sdk)

---

**Made with ❤️ by the EdgeX Team**
