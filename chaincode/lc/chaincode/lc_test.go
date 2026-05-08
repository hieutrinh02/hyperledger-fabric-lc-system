package chaincode_test

import (
	"encoding/json"
	"testing"
	"time"

	"hyperledger-fabric-lc-system/chaincode/lc/chaincode"
	"hyperledger-fabric-lc-system/chaincode/lc/chaincode/mocks"

	"github.com/hyperledger/fabric-chaincode-go/v2/pkg/cid"
	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
	"github.com/hyperledger/fabric-protos-go-apiv2/ledger/queryresult"
	"github.com/hyperledger/fabric-protos-go-apiv2/peer"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"
)

//go:generate counterfeiter -o mocks/transaction.go -fake-name TransactionContext . transactionContext
type transactionContext interface {
	contractapi.TransactionContextInterface
}

//go:generate counterfeiter -o mocks/chaincodestub.go -fake-name ChaincodeStub . chaincodeStub
type chaincodeStub interface {
	shim.ChaincodeStubInterface
}

//go:generate counterfeiter -o mocks/clientidentity.go -fake-name ClientIdentity . clientIdentity
type clientIdentity interface {
	cid.ClientIdentity
}

//go:generate counterfeiter -o mocks/statequeryiterator.go -fake-name StateQueryIterator . stateQueryIterator
type stateQueryIterator interface {
	shim.StateQueryIteratorInterface
}

var txTime = time.Date(2026, 5, 7, 10, 0, 0, 0, time.UTC)

type lcTestContext struct {
	ctx      *mocks.TransactionContext
	stub     *mocks.ChaincodeStub
	identity *mocks.ClientIdentity
	state    map[string][]byte
	events   map[string][]byte
}

func newLCTestContext(mspID string) *lcTestContext {
	stub := &mocks.ChaincodeStub{}
	identity := &mocks.ClientIdentity{}
	ctx := &mocks.TransactionContext{}
	state := map[string][]byte{}
	events := map[string][]byte{}

	ctx.GetStubReturns(stub)
	ctx.GetClientIdentityReturns(identity)
	identity.GetMSPIDReturns(mspID, nil)

	stub.GetStateCalls(func(key string) ([]byte, error) {
		value, ok := state[key]
		if !ok {
			return nil, nil
		}
		return value, nil
	})
	stub.PutStateCalls(func(key string, value []byte) error {
		state[key] = value
		return nil
	})
	stub.SetEventCalls(func(name string, payload []byte) error {
		events[name] = payload
		return nil
	})
	stub.GetTxTimestampReturns(timestamppb.New(txTime), nil)
	stub.InvokeChaincodeReturns(&peer.Response{Status: 200})

	return &lcTestContext{
		ctx:      ctx,
		stub:     stub,
		identity: identity,
		state:    state,
		events:   events,
	}
}

func (tc *lcTestContext) setMSP(mspID string) {
	tc.identity.GetMSPIDReturns(mspID, nil)
}

func (tc *lcTestContext) putLC(t *testing.T, lc chaincode.LetterOfCredit) {
	t.Helper()

	lcJSON, err := json.Marshal(lc)
	require.NoError(t, err)
	tc.state[lc.ID] = lcJSON
}

func (tc *lcTestContext) getLC(t *testing.T, id string) chaincode.LetterOfCredit {
	t.Helper()

	var lc chaincode.LetterOfCredit
	require.NoError(t, json.Unmarshal(tc.state[id], &lc))
	return lc
}

func (tc *lcTestContext) requireLCEvent(t *testing.T, eventName string, id string, status chaincode.LCStatus) {
	t.Helper()

	var event chaincode.LCEvent
	require.NoError(t, json.Unmarshal(tc.events[eventName], &event))
	require.Equal(t, id, event.ID)
	require.Equal(t, status, event.Status)
}

func newLC(id string, status chaincode.LCStatus) chaincode.LetterOfCredit {
	return chaincode.LetterOfCredit{
		ID:                   id,
		Importer:             chaincode.ImporterOrgMSP,
		Exporter:             chaincode.ExporterOrgMSP,
		IssuingBank:          chaincode.IssuingBankOrgMSP,
		AdvisingBank:         chaincode.AdvisingBankOrgMSP,
		Status:               status,
		Amount:               100000,
		GoodsDescriptionHash: "goods-hash",
		FundingReference:     "FUND-" + id,
		CreatedAt:            txTime,
		UpdatedAt:            txTime,
	}
}

func TestCreateLCFundsIssuingBankAndStoresLC(t *testing.T) {
	tc := newLCTestContext(chaincode.ImporterOrgMSP)

	err := (&chaincode.SmartContract{}).CreateLC(tc.ctx, "LC001", "goods-hash", 100000)
	require.NoError(t, err)

	lc := tc.getLC(t, "LC001")
	require.Equal(t, chaincode.StatusRequested, lc.Status)
	require.Equal(t, chaincode.ImporterOrgMSP, lc.Importer)
	require.Equal(t, chaincode.ExporterOrgMSP, lc.Exporter)
	require.Equal(t, chaincode.IssuingBankOrgMSP, lc.IssuingBank)
	require.Equal(t, chaincode.AdvisingBankOrgMSP, lc.AdvisingBank)
	require.Equal(t, int64(100000), lc.Amount)
	require.Equal(t, "goods-hash", lc.GoodsDescriptionHash)
	require.Equal(t, "FUND-LC001", lc.FundingReference)
	require.Equal(t, txTime, lc.CreatedAt)
	require.Equal(t, txTime, lc.UpdatedAt)

	chaincodeName, args, channel := tc.stub.InvokeChaincodeArgsForCall(0)
	require.Equal(t, "token", chaincodeName)
	require.Equal(t, "", channel)
	require.Equal(t, [][]byte{
		[]byte("Transfer"),
		[]byte(chaincode.IssuingBankOrgMSP),
		[]byte("100000"),
		[]byte("FUND-LC001"),
	}, args)

	tc.requireLCEvent(t, "LC_CREATED", "LC001", chaincode.StatusRequested)
}

func TestCreateLCRejectsUnauthorizedCaller(t *testing.T) {
	tc := newLCTestContext(chaincode.ExporterOrgMSP)

	err := (&chaincode.SmartContract{}).CreateLC(tc.ctx, "LC001", "goods-hash", 100000)
	require.EqualError(t, err, "access denied: expected ImporterOrgMSP, got ExporterOrgMSP")
}

func TestCreateLCRejectsInvalidInput(t *testing.T) {
	contract := &chaincode.SmartContract{}

	tc := newLCTestContext(chaincode.ImporterOrgMSP)
	require.EqualError(t, contract.CreateLC(tc.ctx, "", "goods-hash", 100000), "LC id is required")

	tc = newLCTestContext(chaincode.ImporterOrgMSP)
	require.EqualError(t, contract.CreateLC(tc.ctx, "LC001", "", 100000), "goods description hash is required")

	tc = newLCTestContext(chaincode.ImporterOrgMSP)
	require.EqualError(t, contract.CreateLC(tc.ctx, "LC001", "goods-hash", 0), "amount must be greater than zero")
}

func TestCreateLCRejectsDuplicateID(t *testing.T) {
	tc := newLCTestContext(chaincode.ImporterOrgMSP)
	tc.putLC(t, newLC("LC001", chaincode.StatusRequested))

	err := (&chaincode.SmartContract{}).CreateLC(tc.ctx, "LC001", "goods-hash", 100000)
	require.EqualError(t, err, "LC LC001 already exists")
}

func TestCreateLCReturnsFundingFailure(t *testing.T) {
	tc := newLCTestContext(chaincode.ImporterOrgMSP)
	tc.stub.InvokeChaincodeReturns(&peer.Response{Status: 500, Message: "insufficient balance"})

	err := (&chaincode.SmartContract{}).CreateLC(tc.ctx, "LC001", "goods-hash", 100000)
	require.EqualError(t, err, "LC funding failed: insufficient balance")
}

func TestHappyPathTransitionsToPaid(t *testing.T) {
	tc := newLCTestContext(chaincode.ImporterOrgMSP)
	contract := &chaincode.SmartContract{}

	require.NoError(t, contract.CreateLC(tc.ctx, "LC001", "goods-hash", 100000))
	tc.requireLCEvent(t, "LC_CREATED", "LC001", chaincode.StatusRequested)

	tc.setMSP(chaincode.IssuingBankOrgMSP)
	require.NoError(t, contract.IssueLC(tc.ctx, "LC001"))
	lc := tc.getLC(t, "LC001")
	require.Equal(t, chaincode.StatusIssued, lc.Status)
	require.Equal(t, txTime, lc.UpdatedAt)
	tc.requireLCEvent(t, "LC_ISSUED", "LC001", chaincode.StatusIssued)

	tc.setMSP(chaincode.AdvisingBankOrgMSP)
	require.NoError(t, contract.AdviseLC(tc.ctx, "LC001"))
	lc = tc.getLC(t, "LC001")
	require.Equal(t, chaincode.StatusAdvised, lc.Status)
	require.Equal(t, txTime, lc.UpdatedAt)
	tc.requireLCEvent(t, "LC_ADVISED", "LC001", chaincode.StatusAdvised)

	tc.setMSP(chaincode.ExporterOrgMSP)
	require.NoError(t, contract.ConfirmLC(tc.ctx, "LC001"))
	lc = tc.getLC(t, "LC001")
	require.Equal(t, chaincode.StatusConfirmed, lc.Status)
	require.Equal(t, txTime, lc.UpdatedAt)
	tc.requireLCEvent(t, "LC_CONFIRMED", "LC001", chaincode.StatusConfirmed)

	require.NoError(t, contract.SubmitDocuments(tc.ctx, "LC001", "documents-hash"))
	lc = tc.getLC(t, "LC001")
	require.Equal(t, chaincode.StatusDocumentsSubmitted, lc.Status)
	require.Equal(t, "documents-hash", lc.DocumentsHash)
	require.Equal(t, txTime, lc.UpdatedAt)
	tc.requireLCEvent(t, "LC_DOCUMENTS_SUBMITTED", "LC001", chaincode.StatusDocumentsSubmitted)

	tc.setMSP(chaincode.AdvisingBankOrgMSP)
	require.NoError(t, contract.AdviseDocuments(tc.ctx, "LC001"))
	lc = tc.getLC(t, "LC001")
	require.Equal(t, chaincode.StatusDocumentsAdvised, lc.Status)
	require.Equal(t, txTime, lc.UpdatedAt)
	tc.requireLCEvent(t, "LC_DOCUMENTS_ADVISED", "LC001", chaincode.StatusDocumentsAdvised)

	tc.setMSP(chaincode.IssuingBankOrgMSP)
	require.NoError(t, contract.AcceptDocuments(tc.ctx, "LC001"))
	lc = tc.getLC(t, "LC001")
	require.Equal(t, chaincode.StatusPaid, lc.Status)
	require.Equal(t, "PAY-LC001", lc.PaymentReference)
	require.Equal(t, txTime, lc.PaidAt)
	require.Equal(t, txTime, lc.UpdatedAt)
	tc.requireLCEvent(t, "LC_PAID", "LC001", chaincode.StatusPaid)

	chaincodeName, args, channel := tc.stub.InvokeChaincodeArgsForCall(1)
	require.Equal(t, "token", chaincodeName)
	require.Equal(t, "", channel)
	require.Equal(t, [][]byte{
		[]byte("Transfer"),
		[]byte(chaincode.ExporterOrgMSP),
		[]byte("100000"),
		[]byte("PAY-LC001"),
	}, args)
}

func TestIssueLCRejectsWrongRoleAndStatus(t *testing.T) {
	tc := newLCTestContext(chaincode.IssuingBankOrgMSP)

	err := (&chaincode.SmartContract{}).IssueLC(tc.ctx, "LC001")
	require.EqualError(t, err, "LC LC001 does not exist")

	tc.setMSP(chaincode.ExporterOrgMSP)
	tc.putLC(t, newLC("LC001", chaincode.StatusRequested))
	err = (&chaincode.SmartContract{}).IssueLC(tc.ctx, "LC001")
	require.EqualError(t, err, "access denied: expected IssuingBankOrgMSP, got ExporterOrgMSP")

	tc.setMSP(chaincode.IssuingBankOrgMSP)
	tc.putLC(t, newLC("LC001", chaincode.StatusIssued))
	err = (&chaincode.SmartContract{}).IssueLC(tc.ctx, "LC001")
	require.EqualError(t, err, "invalid LC transition for LC001: expected REQUESTED, got ISSUED")
}

func TestSubmitDocumentsRejectsMissingHash(t *testing.T) {
	tc := newLCTestContext(chaincode.ExporterOrgMSP)

	err := (&chaincode.SmartContract{}).SubmitDocuments(tc.ctx, "LC001", "")
	require.EqualError(t, err, "documents hash is required")
}

func TestAcceptDocumentsRejectsTokenSettlementFailure(t *testing.T) {
	tc := newLCTestContext(chaincode.IssuingBankOrgMSP)
	tc.putLC(t, newLC("LC001", chaincode.StatusDocumentsAdvised))
	tc.stub.InvokeChaincodeReturns(&peer.Response{Status: 500, Message: "insufficient balance"})

	err := (&chaincode.SmartContract{}).AcceptDocuments(tc.ctx, "LC001")
	require.EqualError(t, err, "token settlement failed: insufficient balance")
}

func TestRejectDocumentsByAdvisingBank(t *testing.T) {
	tc := newLCTestContext(chaincode.AdvisingBankOrgMSP)
	tc.putLC(t, newLC("LC001", chaincode.StatusDocumentsSubmitted))

	err := (&chaincode.SmartContract{}).RejectDocuments(tc.ctx, "LC001", "documents mismatch")
	require.NoError(t, err)

	lc := tc.getLC(t, "LC001")
	require.Equal(t, chaincode.StatusRejected, lc.Status)
	require.Equal(t, "documents mismatch", lc.RejectionReason)
	require.Equal(t, txTime, lc.UpdatedAt)
	tc.requireLCEvent(t, "LC_REJECTED", "LC001", chaincode.StatusRejected)
}

func TestRejectDocumentsByIssuingBank(t *testing.T) {
	tc := newLCTestContext(chaincode.IssuingBankOrgMSP)
	tc.putLC(t, newLC("LC001", chaincode.StatusDocumentsAdvised))

	err := (&chaincode.SmartContract{}).RejectDocuments(tc.ctx, "LC001", "documents mismatch")
	require.NoError(t, err)

	lc := tc.getLC(t, "LC001")
	require.Equal(t, chaincode.StatusRejected, lc.Status)
	require.Equal(t, "documents mismatch", lc.RejectionReason)
	require.Equal(t, txTime, lc.UpdatedAt)
	tc.requireLCEvent(t, "LC_REJECTED", "LC001", chaincode.StatusRejected)
}

func TestRejectDocumentsRejectsMissingReason(t *testing.T) {
	tc := newLCTestContext(chaincode.AdvisingBankOrgMSP)

	err := (&chaincode.SmartContract{}).RejectDocuments(tc.ctx, "LC001", "")
	require.EqualError(t, err, "rejection reason is required")
}

func TestRejectDocumentsRejectsWrongStageForIssuingBank(t *testing.T) {
	tc := newLCTestContext(chaincode.IssuingBankOrgMSP)
	tc.putLC(t, newLC("LC001", chaincode.StatusDocumentsSubmitted))

	err := (&chaincode.SmartContract{}).RejectDocuments(tc.ctx, "LC001", "documents mismatch")
	require.EqualError(t, err, "invalid LC transition for LC001: expected DOCUMENTS_ADVISED, got DOCUMENTS_SUBMITTED")
}

func TestGetLCReturnsStoredLC(t *testing.T) {
	tc := newLCTestContext(chaincode.ImporterOrgMSP)
	expected := newLC("LC001", chaincode.StatusRequested)
	tc.putLC(t, expected)

	lc, err := (&chaincode.SmartContract{}).GetLC(tc.ctx, "LC001")
	require.NoError(t, err)
	require.Equal(t, expected.ID, lc.ID)
	require.Equal(t, expected.Status, lc.Status)
}

func TestGetAllLCsReturnsStoredLCs(t *testing.T) {
	tc := newLCTestContext(chaincode.ImporterOrgMSP)
	lc1 := newLC("LC001", chaincode.StatusRequested)
	lc2 := newLC("LC002", chaincode.StatusPaid)
	lc1JSON, err := json.Marshal(lc1)
	require.NoError(t, err)
	lc2JSON, err := json.Marshal(lc2)
	require.NoError(t, err)

	iterator := &mocks.StateQueryIterator{}
	iterator.HasNextReturnsOnCall(0, true)
	iterator.HasNextReturnsOnCall(1, true)
	iterator.HasNextReturnsOnCall(2, false)
	iterator.NextReturnsOnCall(0, &queryresult.KV{Key: lc1.ID, Value: lc1JSON}, nil)
	iterator.NextReturnsOnCall(1, &queryresult.KV{Key: lc2.ID, Value: lc2JSON}, nil)
	tc.stub.GetStateByRangeReturns(iterator, nil)

	lcs, err := (&chaincode.SmartContract{}).GetAllLCs(tc.ctx)
	require.NoError(t, err)
	require.Len(t, lcs, 2)
	require.Equal(t, "LC001", lcs[0].ID)
	require.Equal(t, "LC002", lcs[1].ID)
	require.Equal(t, 1, iterator.CloseCallCount())
}
