package main

import (
	"log"

	"hyperledger-fabric-lc-system/chaincode/lc/chaincode"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

func main() {
	lcChaincode, err := contractapi.NewChaincode(&chaincode.SmartContract{})
	if err != nil {
		log.Panicf("failed to create LC chaincode: %v", err)
	}

	if err := lcChaincode.Start(); err != nil {
		log.Panicf("failed to start LC chaincode: %v", err)
	}
}
