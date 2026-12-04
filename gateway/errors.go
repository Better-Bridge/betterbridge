package gateway

import "errors"

var (
	errGatewayNoName = errors.New("gateway without name found")
	errGatewayExists = errors.New("gateway with that name already exists")
	errNoGateways    = errors.New("no [[gateway]] configured")
	errNoBridges     = errors.New("no bridges configured for gateway")
)
