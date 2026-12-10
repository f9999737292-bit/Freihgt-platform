package writeauthority

import "time"

const (
	AlgorithmEdDSA = "EdDSA"
	TokenType      = "write-authority+jwt"
	Audience       = "bintrans/document-service"

	IssuerGateway  = "bintrans/api-gateway"
	IssuerShipment = "bintrans/shipment-service"

	MaxTTLSeconds    = 60
	ClockSkewSeconds = 5

	ActKindUser    = "USER"
	ActKindService = "SERVICE"

	ActServiceGateway  = "api-gateway"
	ActServiceShipment = "shipment-service"

	HeaderWriteGrant = "X-Bintrans-Write-Grant"
)

var (
	MaxTTL    = MaxTTLSeconds * time.Second
	ClockSkew = ClockSkewSeconds * time.Second
)
