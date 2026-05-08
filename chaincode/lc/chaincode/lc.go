package chaincode

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// Define key names
const tokenChaincodeName = "token"

// LC status
type LCStatus string

const (
	StatusRequested          LCStatus = "REQUESTED"
	StatusIssued             LCStatus = "ISSUED"
	StatusAdvised            LCStatus = "ADVISED"
	StatusConfirmed          LCStatus = "CONFIRMED"
	StatusDocumentsSubmitted LCStatus = "DOCUMENTS_SUBMITTED"
	StatusDocumentsAdvised   LCStatus = "DOCUMENTS_ADVISED"
	StatusRejected           LCStatus = "REJECTED"
	StatusPaid               LCStatus = "PAID"
)

const (
	ImporterOrgMSP     = "ImporterOrgMSP"
	ExporterOrgMSP     = "ExporterOrgMSP"
	IssuingBankOrgMSP  = "IssuingBankOrgMSP"
	AdvisingBankOrgMSP = "AdvisingBankOrgMSP"
)

// SmartContract provides functions
type SmartContract struct {
	contractapi.Contract
}

// LetterOfCredit components
type LetterOfCredit struct {
	ID                   string    `json:"id"`
	Importer             string    `json:"importer"`
	Exporter             string    `json:"exporter"`
	IssuingBank          string    `json:"issuingBank"`
	AdvisingBank         string    `json:"advisingBank"`
	Status               LCStatus  `json:"status"`
	Amount               int64     `json:"amount"`
	GoodsDescriptionHash string    `json:"goodsDescriptionHash"`
	DocumentsHash        string    `json:"documentsHash"`
	RejectionReason      string    `json:"rejectionReason"`
	FundingReference     string    `json:"fundingReference"`
	PaymentReference     string    `json:"paymentReference"`
	PaidAt               time.Time `json:"paidAt"`
	CreatedAt            time.Time `json:"createdAt"`
	UpdatedAt            time.Time `json:"updatedAt"`
}

// LCEvent provides an organized struct for emitting event
type LCEvent struct {
	ID     string   `json:"id"`
	Status LCStatus `json:"status"`
}

// CreateLC allows the importer to fund the issuing bank and create a new LC
func (s *SmartContract) CreateLC(ctx contractapi.TransactionContextInterface, id string, goodsDescriptionHash string, amount int64) error {
	// Check authorization, only importer can create LC
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get client MSP ID: %w", err)
	}
	if mspID != ImporterOrgMSP {
		return fmt.Errorf("access denied: expected %s, got %s", ImporterOrgMSP, mspID)
	}

	// Check input id
	if id == "" {
		return fmt.Errorf("LC id is required")
	}

	// Check input goods description hash
	if goodsDescriptionHash == "" {
		return fmt.Errorf("goods description hash is required")
	}

	// Check input amount
	if amount <= 0 {
		return fmt.Errorf("amount must be greater than zero")
	}

	// Check if id exists
	existing, err := ctx.GetStub().GetState(id)
	if err != nil {
		return fmt.Errorf("failed to read LC %s: %w", id, err)
	}
	if existing != nil {
		return fmt.Errorf("LC %s already exists", id)
	}

	// Get timestamp
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return err
	}
	now := ts.AsTime().UTC()

	// Fund issuing bank
	fundingReference := "FUND-" + id
	response := ctx.GetStub().InvokeChaincode(tokenChaincodeName, [][]byte{
		[]byte("Transfer"),
		[]byte(IssuingBankOrgMSP),
		[]byte(strconv.FormatInt(amount, 10)),
		[]byte(fundingReference),
	}, "")
	if response.Status != shim.OK {
		return fmt.Errorf("LC funding failed: %s", response.Message)
	}

	// Create and save LC
	lc := LetterOfCredit{
		ID:                   id,
		Importer:             ImporterOrgMSP,
		Exporter:             ExporterOrgMSP,
		IssuingBank:          IssuingBankOrgMSP,
		AdvisingBank:         AdvisingBankOrgMSP,
		Status:               StatusRequested,
		Amount:               amount,
		GoodsDescriptionHash: goodsDescriptionHash,
		FundingReference:     fundingReference,
		CreatedAt:            now,
		UpdatedAt:            now,
	}
	lcJSON, err := json.Marshal(lc)
	if err != nil {
		return err
	}
	if err := ctx.GetStub().PutState(lc.ID, lcJSON); err != nil {
		return err
	}

	// Emit event
	eventJSON, err := json.Marshal(LCEvent{ID: lc.ID, Status: lc.Status})
	if err != nil {
		return err
	}
	return ctx.GetStub().SetEvent("LC_CREATED", eventJSON)
}

// IssueLC allows the issuing bank to issue the LC
func (s *SmartContract) IssueLC(ctx contractapi.TransactionContextInterface, id string) error {
	// Check authorization, only issuing bank can issue LC
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get client MSP ID: %w", err)
	}
	if mspID != IssuingBankOrgMSP {
		return fmt.Errorf("access denied: expected %s, got %s", IssuingBankOrgMSP, mspID)
	}

	// Check if id exists
	lcJSON, err := ctx.GetStub().GetState(id)
	if err != nil {
		return fmt.Errorf("failed to read LC %s: %w", id, err)
	}
	if lcJSON == nil {
		return fmt.Errorf("LC %s does not exist", id)
	}

	// Check status
	var lc LetterOfCredit
	if err := json.Unmarshal(lcJSON, &lc); err != nil {
		return err
	}
	if lc.Status != StatusRequested {
		return fmt.Errorf("invalid LC transition for %s: expected %s, got %s", id, StatusRequested, lc.Status)
	}

	// Get timestamp
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return err
	}

	// Update LC
	lc.Status = StatusIssued
	lc.UpdatedAt = ts.AsTime().UTC()

	updatedLCJSON, err := json.Marshal(lc)
	if err != nil {
		return err
	}
	if err := ctx.GetStub().PutState(lc.ID, updatedLCJSON); err != nil {
		return err
	}

	// Emit event
	eventJSON, err := json.Marshal(LCEvent{ID: lc.ID, Status: lc.Status})
	if err != nil {
		return err
	}
	return ctx.GetStub().SetEvent("LC_ISSUED", eventJSON)
}

// AdviseLC allows the advising bank to advise the LC
func (s *SmartContract) AdviseLC(ctx contractapi.TransactionContextInterface, id string) error {
	// Check authorization, only advising bank can advise LC
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get client MSP ID: %w", err)
	}
	if mspID != AdvisingBankOrgMSP {
		return fmt.Errorf("access denied: expected %s, got %s", AdvisingBankOrgMSP, mspID)
	}

	// Check if id exists
	lcJSON, err := ctx.GetStub().GetState(id)
	if err != nil {
		return fmt.Errorf("failed to read LC %s: %w", id, err)
	}
	if lcJSON == nil {
		return fmt.Errorf("LC %s does not exist", id)
	}

	// Check status
	var lc LetterOfCredit
	if err := json.Unmarshal(lcJSON, &lc); err != nil {
		return err
	}
	if lc.Status != StatusIssued {
		return fmt.Errorf("invalid LC transition for %s: expected %s, got %s", id, StatusIssued, lc.Status)
	}

	// Get timestamp
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return err
	}

	// Update LC
	lc.Status = StatusAdvised
	lc.UpdatedAt = ts.AsTime().UTC()

	updatedLCJSON, err := json.Marshal(lc)
	if err != nil {
		return err
	}
	if err := ctx.GetStub().PutState(lc.ID, updatedLCJSON); err != nil {
		return err
	}

	// Emit event
	eventJSON, err := json.Marshal(LCEvent{ID: lc.ID, Status: lc.Status})
	if err != nil {
		return err
	}
	return ctx.GetStub().SetEvent("LC_ADVISED", eventJSON)
}

// ConfirmLC allows the exporter to confirm the LC
func (s *SmartContract) ConfirmLC(ctx contractapi.TransactionContextInterface, id string) error {
	// Check authorization, only exporter can confirm LC
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get client MSP ID: %w", err)
	}
	if mspID != ExporterOrgMSP {
		return fmt.Errorf("access denied: expected %s, got %s", ExporterOrgMSP, mspID)
	}

	// Check if id exists
	lcJSON, err := ctx.GetStub().GetState(id)
	if err != nil {
		return fmt.Errorf("failed to read LC %s: %w", id, err)
	}
	if lcJSON == nil {
		return fmt.Errorf("LC %s does not exist", id)
	}

	// Check status
	var lc LetterOfCredit
	if err := json.Unmarshal(lcJSON, &lc); err != nil {
		return err
	}
	if lc.Status != StatusAdvised {
		return fmt.Errorf("invalid LC transition for %s: expected %s, got %s", id, StatusAdvised, lc.Status)
	}

	// Get timestamp
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return err
	}

	// Update LC
	lc.Status = StatusConfirmed
	lc.UpdatedAt = ts.AsTime().UTC()

	updatedLCJSON, err := json.Marshal(lc)
	if err != nil {
		return err
	}
	if err := ctx.GetStub().PutState(lc.ID, updatedLCJSON); err != nil {
		return err
	}

	// Emit event
	eventJSON, err := json.Marshal(LCEvent{ID: lc.ID, Status: lc.Status})
	if err != nil {
		return err
	}
	return ctx.GetStub().SetEvent("LC_CONFIRMED", eventJSON)
}

// SubmitDocuments allows the exporter to submit documents after delivering goods to importer
func (s *SmartContract) SubmitDocuments(ctx contractapi.TransactionContextInterface, id string, documentsHash string) error {
	// Check authorization, only exporter can submit documents
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get client MSP ID: %w", err)
	}
	if mspID != ExporterOrgMSP {
		return fmt.Errorf("access denied: expected %s, got %s", ExporterOrgMSP, mspID)
	}

	// Check input documents hash
	if documentsHash == "" {
		return fmt.Errorf("documents hash is required")
	}

	// Check if id exists
	lcJSON, err := ctx.GetStub().GetState(id)
	if err != nil {
		return fmt.Errorf("failed to read LC %s: %w", id, err)
	}
	if lcJSON == nil {
		return fmt.Errorf("LC %s does not exist", id)
	}

	// Check status
	var lc LetterOfCredit
	if err := json.Unmarshal(lcJSON, &lc); err != nil {
		return err
	}
	if lc.Status != StatusConfirmed {
		return fmt.Errorf("invalid LC transition for %s: expected %s, got %s", id, StatusConfirmed, lc.Status)
	}

	// Get timestamp
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return err
	}

	// Update LC
	lc.Status = StatusDocumentsSubmitted
	lc.DocumentsHash = documentsHash
	lc.UpdatedAt = ts.AsTime().UTC()

	updatedLCJSON, err := json.Marshal(lc)
	if err != nil {
		return err
	}
	if err := ctx.GetStub().PutState(lc.ID, updatedLCJSON); err != nil {
		return err
	}

	// Emit event
	eventJSON, err := json.Marshal(LCEvent{ID: lc.ID, Status: lc.Status})
	if err != nil {
		return err
	}
	return ctx.GetStub().SetEvent("LC_DOCUMENTS_SUBMITTED", eventJSON)
}

// AdviseDocuments allows the advising bank to advise submitted documents to the issuing bank
func (s *SmartContract) AdviseDocuments(ctx contractapi.TransactionContextInterface, id string) error {
	// Check authorization, only advising bank can advise documents
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get client MSP ID: %w", err)
	}
	if mspID != AdvisingBankOrgMSP {
		return fmt.Errorf("access denied: expected %s, got %s", AdvisingBankOrgMSP, mspID)
	}

	// Check if id exists
	lcJSON, err := ctx.GetStub().GetState(id)
	if err != nil {
		return fmt.Errorf("failed to read LC %s: %w", id, err)
	}
	if lcJSON == nil {
		return fmt.Errorf("LC %s does not exist", id)
	}

	// Check status
	var lc LetterOfCredit
	if err := json.Unmarshal(lcJSON, &lc); err != nil {
		return err
	}
	if lc.Status != StatusDocumentsSubmitted {
		return fmt.Errorf("invalid LC transition for %s: expected %s, got %s", id, StatusDocumentsSubmitted, lc.Status)
	}

	// Get timestamp
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return err
	}

	// Update LC
	lc.Status = StatusDocumentsAdvised
	lc.UpdatedAt = ts.AsTime().UTC()

	updatedLCJSON, err := json.Marshal(lc)
	if err != nil {
		return err
	}
	if err := ctx.GetStub().PutState(lc.ID, updatedLCJSON); err != nil {
		return err
	}

	// Emit event
	eventJSON, err := json.Marshal(LCEvent{ID: lc.ID, Status: lc.Status})
	if err != nil {
		return err
	}
	return ctx.GetStub().SetEvent("LC_DOCUMENTS_ADVISED", eventJSON)
}

// AcceptDocuments allows the issuing bank to accept the documents and pay the exporter
func (s *SmartContract) AcceptDocuments(ctx contractapi.TransactionContextInterface, id string) error {
	// Check authorization, only issuing bank can accept documents
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get client MSP ID: %w", err)
	}
	if mspID != IssuingBankOrgMSP {
		return fmt.Errorf("access denied: expected %s, got %s", IssuingBankOrgMSP, mspID)
	}

	// Check if id exists
	lcJSON, err := ctx.GetStub().GetState(id)
	if err != nil {
		return fmt.Errorf("failed to read LC %s: %w", id, err)
	}
	if lcJSON == nil {
		return fmt.Errorf("LC %s does not exist", id)
	}

	// Check status
	var lc LetterOfCredit
	if err := json.Unmarshal(lcJSON, &lc); err != nil {
		return err
	}
	if lc.Status != StatusDocumentsAdvised {
		return fmt.Errorf("invalid LC transition for %s: expected %s, got %s", id, StatusDocumentsAdvised, lc.Status)
	}

	// Pay the exporter
	paymentReference := "PAY-" + id
	response := ctx.GetStub().InvokeChaincode(tokenChaincodeName, [][]byte{
		[]byte("Transfer"),
		[]byte(ExporterOrgMSP),
		[]byte(strconv.FormatInt(lc.Amount, 10)),
		[]byte(paymentReference),
	}, "")
	if response.Status != shim.OK {
		return fmt.Errorf("token settlement failed: %s", response.Message)
	}

	// Get timestamp
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return err
	}

	// Update LC
	paidAt := ts.AsTime().UTC()
	lc.Status = StatusPaid
	lc.PaymentReference = paymentReference
	lc.PaidAt = paidAt
	lc.UpdatedAt = paidAt

	updatedLCJSON, err := json.Marshal(lc)
	if err != nil {
		return err
	}
	if err := ctx.GetStub().PutState(lc.ID, updatedLCJSON); err != nil {
		return err
	}

	// Emit event
	eventJSON, err := json.Marshal(LCEvent{ID: lc.ID, Status: lc.Status})
	if err != nil {
		return err
	}
	return ctx.GetStub().SetEvent("LC_PAID", eventJSON)
}

// RejectDocuments allows issuing bank and advising bank to reject the documents
func (s *SmartContract) RejectDocuments(ctx contractapi.TransactionContextInterface, id string, reason string) error {
	// Check authorization, only issuing and advising bank can reject documents
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return fmt.Errorf("failed to get client MSP ID: %w", err)
	}
	if mspID != IssuingBankOrgMSP && mspID != AdvisingBankOrgMSP {
		return fmt.Errorf("access denied: MSP %s is not allowed", mspID)
	}

	// Check input reason
	if reason == "" {
		return fmt.Errorf("rejection reason is required")
	}

	// Check if id exists
	lcJSON, err := ctx.GetStub().GetState(id)
	if err != nil {
		return fmt.Errorf("failed to read LC %s: %w", id, err)
	}
	if lcJSON == nil {
		return fmt.Errorf("LC %s does not exist", id)
	}

	// Check status
	var lc LetterOfCredit
	if err := json.Unmarshal(lcJSON, &lc); err != nil {
		return err
	}
	expectedStatus := StatusDocumentsSubmitted
	if mspID == IssuingBankOrgMSP {
		expectedStatus = StatusDocumentsAdvised
	}
	if lc.Status != expectedStatus {
		return fmt.Errorf("invalid LC transition for %s: expected %s, got %s", id, expectedStatus, lc.Status)
	}

	// Get timestamp
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return err
	}

	// Update LC
	lc.Status = StatusRejected
	lc.RejectionReason = reason
	lc.UpdatedAt = ts.AsTime().UTC()

	updatedLCJSON, err := json.Marshal(lc)
	if err != nil {
		return err
	}
	if err := ctx.GetStub().PutState(lc.ID, updatedLCJSON); err != nil {
		return err
	}

	// Emit event
	eventJSON, err := json.Marshal(LCEvent{ID: lc.ID, Status: lc.Status})
	if err != nil {
		return err
	}
	return ctx.GetStub().SetEvent("LC_REJECTED", eventJSON)
}

// GetLC returns the LC stored in the world state
func (s *SmartContract) GetLC(ctx contractapi.TransactionContextInterface, id string) (*LetterOfCredit, error) {
	// Check authorization
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return nil, fmt.Errorf("failed to get client MSP ID: %w", err)
	}
	if mspID != ImporterOrgMSP && mspID != ExporterOrgMSP && mspID != IssuingBankOrgMSP && mspID != AdvisingBankOrgMSP {
		return nil, fmt.Errorf("access denied: MSP %s is not allowed", mspID)
	}

	// Check if id exists
	lcJSON, err := ctx.GetStub().GetState(id)
	if err != nil {
		return nil, fmt.Errorf("failed to read LC %s: %w", id, err)
	}
	if lcJSON == nil {
		return nil, fmt.Errorf("LC %s does not exist", id)
	}

	// Check status
	var lc LetterOfCredit
	if err := json.Unmarshal(lcJSON, &lc); err != nil {
		return nil, err
	}
	return &lc, nil
}

// GetAllLCs returns all LCs found in the world state
func (s *SmartContract) GetAllLCs(ctx contractapi.TransactionContextInterface) ([]*LetterOfCredit, error) {
	// Check authorization
	mspID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return nil, fmt.Errorf("failed to get client MSP ID: %w", err)
	}
	if mspID != ImporterOrgMSP && mspID != ExporterOrgMSP && mspID != IssuingBankOrgMSP && mspID != AdvisingBankOrgMSP {
		return nil, fmt.Errorf("access denied: MSP %s is not allowed", mspID)
	}

	// Query
	iterator, err := ctx.GetStub().GetStateByRange("", "")
	if err != nil {
		return nil, err
	}
	defer iterator.Close()

	var lcs []*LetterOfCredit
	for iterator.HasNext() {
		response, err := iterator.Next()
		if err != nil {
			return nil, err
		}

		var lc LetterOfCredit
		if err := json.Unmarshal(response.Value, &lc); err != nil {
			return nil, err
		}
		lcs = append(lcs, &lc)
	}
	return lcs, nil
}
