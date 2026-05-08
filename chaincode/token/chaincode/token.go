package chaincode

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// Define key names
const (
	ImporterOrgMSP = "ImporterOrgMSP"
	totalSupplyKey = "totalSupply"
)

// SmartContract provides functions
type SmartContract struct {
	contractapi.Contract
}

// TransferEvent provides an organized struct for emitting transfer event
type TransferEvent struct {
	From      string    `json:"from"`
	To        string    `json:"to"`
	Amount    int64     `json:"amount"`
	Reference string    `json:"reference"`
	CreatedAt time.Time `json:"createdAt"`
}

// Mint tokens to importer
func (s *SmartContract) Mint(ctx contractapi.TransactionContextInterface, amount int64) error {
	// Check minter authorization, only importer can mint
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get client MSP ID: %w", err)
	}
	if mspID != ImporterOrgMSP {
		return fmt.Errorf("access denied: expected %s, got %s", ImporterOrgMSP, mspID)
	}

	// Check input amount
	if amount <= 0 {
		return fmt.Errorf("amount must be greater than zero")
	}

	// Get importer balance
	balance, err := getBalance(ctx, ImporterOrgMSP)
	if err != nil {
		return err
	}

	// Get total supply
	totalSupply, err := s.TotalSupply(ctx)
	if err != nil {
		return err
	}

	// Add balance
	updatedBalance := balance + amount
	if updatedBalance < balance || updatedBalance < amount {
		return fmt.Errorf("addition overflow: %d + %d", balance, amount)
	}

	// Add total supply
	updatedTotalSupply := totalSupply + amount
	if updatedTotalSupply < totalSupply || updatedTotalSupply < amount {
		return fmt.Errorf("addition overflow: %d + %d", totalSupply, amount)
	}

	// Save states
	if err := putBalance(ctx, ImporterOrgMSP, updatedBalance); err != nil {
		return err
	}
	if err := putSupply(ctx, updatedTotalSupply); err != nil {
		return err
	}

	// Emit event
	return emitTransfer(ctx, "0x0", ImporterOrgMSP, amount, "MINT")
}

// Transfer tokens from caller to recipient
func (s *SmartContract) Transfer(ctx contractapi.TransactionContextInterface, to string, amount int64, reference string) error {
	// Get ID of submitting client identity
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get client MSP ID: %w", err)
	}

	// Check input to account
	if to == "" {
		return fmt.Errorf("to account is required")
	}

	// Check input amount
	if amount <= 0 {
		return fmt.Errorf("amount must be greater than zero")
	}

	// Check self transfer
	if mspID == to {
		return fmt.Errorf("cannot self-transfer")
	}

	// Get caller balance
	fromBalance, err := getBalance(ctx, mspID)
	if err != nil {
		return err
	}

	// Check caller balance
	if fromBalance < amount {
		return fmt.Errorf("insufficient balance for %s: have %d, need %d", mspID, fromBalance, amount)
	}

	// Get recipient balance
	toBalance, err := getBalance(ctx, to)
	if err != nil {
		return err
	}

	// Update balance
	updatedFromBalance := fromBalance - amount
	updatedToBalance := toBalance + amount
	if updatedToBalance < toBalance || updatedToBalance < amount {
		return fmt.Errorf("addition overflow: %d + %d", toBalance, amount)
	}

	// Save states
	if err := putBalance(ctx, mspID, updatedFromBalance); err != nil {
		return err
	}
	if err := putBalance(ctx, to, updatedToBalance); err != nil {
		return err
	}

	// Emit event
	return emitTransfer(ctx, mspID, to, amount, reference)
}

// BalanceOf returns the balance for an MSP-level account such as ImporterOrgMSP
func (s *SmartContract) BalanceOf(ctx contractapi.TransactionContextInterface, account string) (int64, error) {
	if account == "" {
		return 0, fmt.Errorf("account is required")
	}
	return getBalance(ctx, account)
}

// TotalSupply returns the current total token supply amount
func (s *SmartContract) TotalSupply(ctx contractapi.TransactionContextInterface) (int64, error) {
	// Read state supply
	supplyBytes, err := ctx.GetStub().GetState(totalSupplyKey)
	if err != nil {
		return 0, fmt.Errorf("failed to read supply for %s: %w", totalSupplyKey, err)
	}

	// If supply doesn't yet exist, return 0
	if supplyBytes == nil {
		return 0, nil
	}

	// Convert bytes to integer supply
	supply, err := strconv.ParseInt(string(supplyBytes), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid supply for %s: %w", totalSupplyKey, err)
	}

	// Return supply
	return supply, nil
}

// getBalance method to read state balance
func getBalance(ctx contractapi.TransactionContextInterface, account string) (int64, error) {
	// Read state balance
	balanceBytes, err := ctx.GetStub().GetState("balance:" + account)
	if err != nil {
		return 0, fmt.Errorf("failed to read balance for %s: %w", account, err)
	}

	// If balance doesn't yet exist, return 0
	if balanceBytes == nil {
		return 0, nil
	}

	// Convert bytes to integer balance
	balance, err := strconv.ParseInt(string(balanceBytes), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid balance for %s: %w", account, err)
	}

	// Return balance
	return balance, nil
}

// putBalance method to save state balance
func putBalance(ctx contractapi.TransactionContextInterface, account string, balance int64) error {
	return ctx.GetStub().PutState("balance:"+account, []byte(strconv.FormatInt(balance, 10)))
}

// putSupply method to save state supply
func putSupply(ctx contractapi.TransactionContextInterface, supply int64) error {
	return ctx.GetStub().PutState(totalSupplyKey, []byte(strconv.FormatInt(supply, 10)))
}

// emitTransfer method to emit TransferEvent
func emitTransfer(ctx contractapi.TransactionContextInterface, from string, to string, amount int64, reference string) error {
	// Get timestamp
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return err
	}

	// Create event
	eventJSON, err := json.Marshal(TransferEvent{
		From:      from,
		To:        to,
		Amount:    amount,
		Reference: reference,
		CreatedAt: ts.AsTime().UTC(),
	})
	if err != nil {
		return err
	}

	return ctx.GetStub().SetEvent("Transfer", eventJSON)
}
