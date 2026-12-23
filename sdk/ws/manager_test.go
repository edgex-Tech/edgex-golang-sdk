package ws

import (
	"encoding/json"
	"sync/atomic"
	"testing"
)

func TestNewManagerWithConfigDefaults(t *testing.T) {
	manager := NewManagerWithConfig("wss://quote.example.com/", 1001, &ManagerConfig{})

	if manager.privateWSPath != "/api/v1/private/ws" {
		t.Fatalf("unexpected private ws path: got %s", manager.privateWSPath)
	}
	if manager.baseURL != "wss://quote.example.com" {
		t.Fatalf("unexpected baseURL normalization: got %s", manager.baseURL)
	}
}

func TestNewManagerDefaults(t *testing.T) {
	manager := NewManager("wss://quote.example.com", 1001, "test-key", "test-pass", "test-secret")

	if manager.apiKey != "test-key" {
		t.Fatalf("unexpected apiKey: got %s", manager.apiKey)
	}
	if manager.apiPassphrase != "test-pass" {
		t.Fatalf("unexpected apiPassphrase: got %s", manager.apiPassphrase)
	}
}

func TestTradeEventDispatchesByDataGroup(t *testing.T) {
	client := NewClient("wss://quote.example.com/api/v1/private/ws", true, 1001, "", "", "")

	var accountCalls atomic.Int32
	var orderCalls atomic.Int32
	var positionTermCalls atomic.Int32
	var eventCalls atomic.Int32

	client.OnMessage("account", func(message []byte) {
		accountCalls.Add(1)
	})
	client.OnMessage("order", func(message []byte) {
		orderCalls.Add(1)
	})
	client.OnMessage("positionTermList", func(message []byte) {
		positionTermCalls.Add(1)
	})
	client.OnMessage("trade-event", func(message []byte) {
		eventCalls.Add(1)
	})

	message := []byte(`{
		"type":"trade-event",
		"content":{
			"event":"ORDER_UPDATE",
			"version":1,
			"time":1773832863190,
			"accountId":0,
			"data":{
				"account":[{"id":"1","positionMode":"HEDGE"}],
				"order":[{"orderId":"2","positionSide":"LONG","fillType":"NORMAL"}],
				"positionTermList":[{"termCount":4,"positionSide":"SHORT","lastCloseFillType":"LIQUIDATE_HEDGE"}]
			}
		}
	}`)

	client.dispatchMessage(message)

	if eventCalls.Load() != 1 {
		t.Fatalf("expected trade-event handler to be called once, got %d", eventCalls.Load())
	}
	if accountCalls.Load() != 1 {
		t.Fatalf("expected account handler to be called once, got %d", accountCalls.Load())
	}
	if orderCalls.Load() != 1 {
		t.Fatalf("expected order handler to be called once, got %d", orderCalls.Load())
	}
	if positionTermCalls.Load() != 1 {
		t.Fatalf("expected positionTermList handler to be called once, got %d", positionTermCalls.Load())
	}
}

func TestTradeEventRealGatewayStringAccountIDAndEmptyGroups(t *testing.T) {
	client := NewClient("wss://quote.example.com/api/v1/private/ws", true, 830130555247919588, "", "", "")

	var tradeEventCalls atomic.Int32
	var modeEventCalls atomic.Int32
	var orderCalls atomic.Int32
	var positionCalls atomic.Int32
	var positionTermCalls atomic.Int32
	var emptyCollateralCalls atomic.Int32

	client.OnMessage("trade-event", func(message []byte) {
		tradeEventCalls.Add(1)
	})
	client.OnMessage("POSITION_MODE_UPDATE", func(message []byte) {
		modeEventCalls.Add(1)
	})
	client.OnMessage("order", func(message []byte) {
		orderCalls.Add(1)
	})
	client.OnMessage("position", func(message []byte) {
		positionCalls.Add(1)
	})
	client.OnMessage("positionTermList", func(message []byte) {
		positionTermCalls.Add(1)
	})
	client.OnMessage("collateral", func(message []byte) {
		emptyCollateralCalls.Add(1)
	})

	// Real edgex-websocket-gateway payload shape: accountId is a JSON string and unused data groups are empty arrays.
	realPayload := []byte(`{
		"type":"trade-event",
		"content":{
			"event":"POSITION_MODE_UPDATE",
			"version":42,
			"time":1773832863190,
			"accountId":"830130555247919588",
			"positionSource":"NORMAL",
			"data":{
				"account":[{"id":"830130555247919588","positionMode":"HEDGE"}],
				"collateral":[],
				"collateralTransaction":[],
				"position":[{"accountId":"830130555247919588","contractId":"10000001","positionSide":"SHORT","openSize":"-0.01"}],
				"positionTransaction":[],
				"deposit":[],
				"withdraw":[],
				"transferIn":[],
				"transferOut":[],
				"order":[{"id":"9001","contractId":"10000001","positionSide":"LONG","fillType":"NORMAL"}],
				"orderFillTransaction":[],
				"bonusBalanceChangeEvent":[],
				"forceWithdrawList":[],
				"forceTradeList":[],
				"oraclePriceList":[],
				"positionTermList":[{"accountId":"830130555247919588","contractId":"10000001","positionSide":"SHORT","termCount":2,"lastCloseFillType":"LIQUIDATE_HEDGE"}],
				"strategy":[]
			}
		}
	}`)

	var parsed TradeEvent
	if err := json.Unmarshal(realPayload, &parsed); err != nil {
		t.Fatalf("failed to unmarshal real gateway trade-event with string accountId: %v", err)
	}
	if parsed.Content.AccountID != 830130555247919588 {
		t.Fatalf("unexpected parsed AccountID: got %d, want 830130555247919588", parsed.Content.AccountID)
	}
	if parsed.Content.Version != 42 {
		t.Fatalf("unexpected parsed Version: got %d, want 42", parsed.Content.Version)
	}

	client.dispatchMessage(realPayload)

	if tradeEventCalls.Load() != 1 {
		t.Fatalf("expected trade-event handler to be called once, got %d", tradeEventCalls.Load())
	}
	if modeEventCalls.Load() != 1 {
		t.Fatalf("expected POSITION_MODE_UPDATE handler to be called once, got %d", modeEventCalls.Load())
	}
	if orderCalls.Load() != 1 {
		t.Fatalf("expected order handler to be called once, got %d", orderCalls.Load())
	}
	if positionCalls.Load() != 1 {
		t.Fatalf("expected position handler to be called once, got %d", positionCalls.Load())
	}
	if positionTermCalls.Load() != 1 {
		t.Fatalf("expected positionTermList handler to be called once, got %d", positionTermCalls.Load())
	}
	if emptyCollateralCalls.Load() != 0 {
		t.Fatalf("expected empty collateral group not to trigger handler, got %d", emptyCollateralCalls.Load())
	}
}
