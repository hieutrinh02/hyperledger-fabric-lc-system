package main

import (
	"log"

	"hyperledger-fabric-lc-system/chaincode/token/chaincode"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

func main() {
	tokenChaincode, err := contractapi.NewChaincode(&chaincode.SmartContract{})
	if err != nil {
		log.Panicf("failed to create token chaincode: %v", err)
	}

	if err := tokenChaincode.Start(); err != nil {
		log.Panicf("failed to start token chaincode: %v", err)
	}
}
