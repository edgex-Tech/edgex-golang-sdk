// Example demonstrating streamlined order amendment and chase flows with the EdgeX Go SDK.
//
// Workflow:
//  1. Create a resting BUY limit order safely below the current best bid.
//  2. Amend only its price via client.AmendOrder (reuses cached ContractId, Size, and L2OrderHash).
//  3. Amend only its size via client.AmendOrder (reuses the updated cached Price).
//  4. Chase the order to the current best bid with just OrderId via client.ChaseOrder
//     (auto-resolving ContractId, Side, L2OrderHash, live depth, and tick-aligned L2PriceBound).
//  5. Query amendment records via client.GetOrderAmendmentByClientOrderId.
//  6. Cancel the order on exit via defer so no stray order remains open.
//
// Required environment variables:
//
//	EDGEX_ACCOUNT_ID          - Numeric account ID
//	EDGEX_API_KEY             - HMAC API key
//	EDGEX_API_SECRET          - HMAC API secret
//	EDGEX_API_PASSPHRASE      - HMAC API passphrase
//	EDGEX_SIGNER_PRIVATE_KEY  - Trading signer private key (hex)
//
// Optional environment variables:
//
//	EDGEX_BASE_URL            - API base URL (default: https://edgex-prod-v2.edgex.exchange)
//	EDGEX_CONTRACT_ID         - Contract ID (default: 10000002)
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/edgex-Tech/edgex-golang-sdk/v2/sdk"
	"github.com/edgex-Tech/edgex-golang-sdk/v2/sdk/order"
	"github.com/edgex-Tech/edgex-golang-sdk/v2/sdk/quote"
	"github.com/shopspring/decimal"
)

func printJSON(label string, v interface{}) {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		log.Printf("%s: marshal error: %v", label, err)
		return
	}
	fmt.Printf("%s:\n%s\n\n", label, string(raw))
}

func alignDown(price, tick decimal.Decimal) string {
	return price.Div(tick).Floor().Mul(tick).String()
}

func main() {
	baseURL := os.Getenv("EDGEX_BASE_URL")
	if baseURL == "" {
		baseURL = "https://edgex-prod-v2.edgex.exchange"
	}
	contractID := os.Getenv("EDGEX_CONTRACT_ID")
	if contractID == "" {
		contractID = "10000002"
	}
	accountID, err := strconv.ParseInt(os.Getenv("EDGEX_ACCOUNT_ID"), 10, 64)
	if err != nil {
		log.Fatalf("EDGEX_ACCOUNT_ID must be a valid integer: %v", err)
	}

	client, err := sdk.NewClient(&sdk.ClientConfig{
		BaseURL:       baseURL,
		AccountID:     accountID,
		APIKey:        os.Getenv("EDGEX_API_KEY"),
		APISecret:     os.Getenv("EDGEX_API_SECRET"),
		APIPassphrase: os.Getenv("EDGEX_API_PASSPHRASE"),
		SignerPriKey:  os.Getenv("EDGEX_SIGNER_PRIVATE_KEY"),
	})
	if err != nil {
		log.Fatalf("Failed to create client: %v", err)
	}

	ctx := context.Background()

	// Load contract metadata to choose valid initial price and order sizes for this demo.
	metaResp, err := client.GetMetaData(ctx)
	if err != nil {
		log.Fatalf("Failed to get metadata: %v", err)
	}
	var tickSize, stepSize, minSize decimal.Decimal
	found := false
	for _, c := range metaResp.Data.ContractList {
		if c.ContractId == contractID {
			tickSize = decimal.RequireFromString(c.TickSize)
			stepSize = decimal.RequireFromString(c.StepSize)
			minSize = decimal.RequireFromString(c.MinOrderSize)
			found = true
			break
		}
	}
	if !found {
		log.Fatalf("Contract %s not found in metadata", contractID)
	}

	depthResp, err := client.GetOrderBookDepth(ctx, quote.GetOrderBookDepthParams{
		ContractID: contractID,
		Size:       15,
	})
	if err != nil || len(depthResp.Data) == 0 || len(depthResp.Data[0].Bids) == 0 || depthResp.Data[0].Bids[0].Price == nil {
		log.Fatalf("Failed to get order book depth: %v", err)
	}
	bestBid := decimal.RequireFromString(*depthResp.Data[0].Bids[0].Price)

	initialPrice := alignDown(bestBid.Mul(decimal.RequireFromString("0.90")), tickSize)
	amendedPrice := alignDown(bestBid.Mul(decimal.RequireFromString("0.92")), tickSize)
	initialSize := minSize.String()
	amendedSize := minSize.Add(stepSize).String()

	// 1. Place a resting limit order.
	createResp, err := client.CreateOrder(ctx, &order.CreateOrderParams{
		ContractId: contractID,
		Side:       order.OrderSideBuy,
		Type:       order.OrderTypeLimit,
		Price:      initialPrice,
		Size:       initialSize,
	})
	if err != nil {
		log.Fatalf("Failed to create order: %v", err)
	}
	orderID := *createResp.Data.OrderId
	fmt.Printf("Created order %s @ %s x %s\n\n", orderID, initialPrice, initialSize)

	defer func() {
		cancelResp, cancelErr := client.CancelOrder(ctx, &order.CancelOrderParams{
			OrderId: orderID,
		})
		if cancelErr != nil {
			log.Printf("Failed to cancel order %s: %v", orderID, cancelErr)
			return
		}
		printJSON("CancelOrder Response", cancelResp)
	}()

	// 2. Price-only amend (0 extra lookups; reuses cached ContractId, Size, and L2OrderHash).
	amendPriceResp, err := client.AmendOrder(ctx, &order.AmendOrderParams{
		OrderId: orderID,
		Price:   amendedPrice,
	})
	if err != nil {
		log.Fatalf("Failed to amend order price: %v", err)
	}
	printJSON("Price Amend Response", amendPriceResp)

	// 3. Size-only amend (0 extra lookups; reuses updated cached Price and L2OrderHash).
	amendSizeResp, err := client.AmendOrder(ctx, &order.AmendOrderParams{
		OrderId: orderID,
		Size:    amendedSize,
	})
	if err != nil {
		log.Fatalf("Failed to amend order size: %v", err)
	}
	printJSON("Size Amend Response", amendSizeResp)

	// 4. One-line chase to the current best bid.
	chaseResp, err := client.ChaseOrder(ctx, &order.ChaseOrderParams{
		OrderId: orderID,
	})
	if err != nil {
		log.Fatalf("Failed to chase order: %v", err)
	}
	printJSON("ChaseOrder Response", chaseResp)

	// 5. Query all amendment / chase records by their returned clientRequestIds.
	records, err := client.GetOrderAmendmentByClientOrderId(ctx, []string{
		*amendPriceResp.Data.ClientRequestId,
		*amendSizeResp.Data.ClientRequestId,
		*chaseResp.Data.ClientRequestId,
	})
	if err != nil {
		log.Fatalf("Failed to query order amendments: %v", err)
	}
	printJSON("GetOrderAmendmentByClientOrderId Response", records)
}
