package orders

import (
	"fmt"
	"math/big"
	"strings"

	"example.com/ordergateway/contract"
)

const (
	SymbolTSMC = "2330"

	SideBuy  = "buy"
	SideSell = "sell"
)

type ValidationError struct {
	Code    string
	Message string
}

func (e ValidationError) Error() string {
	return e.Message
}

func ValidatePlaceOrderRequest(request contract.PlaceOrderRequest) error {
	request.AccountID = strings.TrimSpace(request.AccountID)
	request.ClientRequestID = strings.TrimSpace(request.ClientRequestID)
	request.Symbol = strings.TrimSpace(request.Symbol)
	request.Side = strings.TrimSpace(request.Side)
	request.Quantity = strings.TrimSpace(request.Quantity)

	switch {
	case request.AccountID == "":
		return ValidationError{Code: "missing_account_id", Message: "account_id is required"}
	case request.ClientRequestID == "":
		return ValidationError{Code: "missing_client_request_id", Message: "client_request_id is required"}
	case request.Symbol == "":
		return ValidationError{Code: "missing_symbol", Message: "symbol is required"}
	case request.Side == "":
		return ValidationError{Code: "missing_side", Message: "side is required"}
	case request.Quantity == "":
		return ValidationError{Code: "missing_quantity", Message: "quantity is required"}
	}

	if request.Symbol != SymbolTSMC {
		return ValidationError{Code: "unsupported_symbol", Message: fmt.Sprintf("symbol must be %q", SymbolTSMC)}
	}

	if request.Side != SideBuy && request.Side != SideSell {
		return ValidationError{Code: "unsupported_side", Message: "side must be \"buy\" or \"sell\""}
	}

	if !isPositiveWholeNumber(request.Quantity) {
		return ValidationError{Code: "invalid_quantity", Message: "quantity must be a positive whole number"}
	}

	return nil
}

func NormalizePlaceOrderRequest(request contract.PlaceOrderRequest) contract.PlaceOrderRequest {
	return contract.PlaceOrderRequest{
		AccountID:       strings.TrimSpace(request.AccountID),
		ClientRequestID: strings.TrimSpace(request.ClientRequestID),
		Symbol:          strings.TrimSpace(request.Symbol),
		Side:            strings.TrimSpace(request.Side),
		Quantity:        strings.TrimSpace(request.Quantity),
	}
}

func isPositiveWholeNumber(value string) bool {
	if strings.HasPrefix(value, "+") || strings.HasPrefix(value, "-") {
		return false
	}

	quantity := new(big.Int)
	if _, ok := quantity.SetString(value, 10); !ok {
		return false
	}

	return quantity.Sign() > 0
}
