package chaincode_test

import (
	"encoding/json"
	"testing"
	"time"

	"hyperledger-fabric-lc-system/chaincode/token/chaincode"
	"hyperledger-fabric-lc-system/chaincode/token/chaincode/mocks"

	"github.com/hyperledger/fabric-chaincode-go/v2/pkg/cid"
	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const totalSupplyKey = "totalSupply"

var txTime = time.Date(2026, 5, 7, 10, 0, 0, 0, time.UTC)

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

type tokenTestContext struct {
	ctx      *mocks.TransactionContext
	stub     *mocks.ChaincodeStub
	identity *mocks.ClientIdentity
	state    map[string][]byte
	events   map[string][]byte
}

func newTokenTestContext(mspID string) *tokenTestContext {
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

	return &tokenTestContext{
		ctx:      ctx,
		stub:     stub,
		identity: identity,
		state:    state,
		events:   events,
	}
}

func TestMintCreditsImporterAndTotalSupply(t *testing.T) {
	tc := newTokenTestContext(chaincode.ImporterOrgMSP)

	err := (&chaincode.SmartContract{}).Mint(tc.ctx, 100)
	require.NoError(t, err)

	require.Equal(t, "100", string(tc.state["balance:"+chaincode.ImporterOrgMSP]))
	require.Equal(t, "100", string(tc.state[totalSupplyKey]))

	var event chaincode.TransferEvent
	require.NoError(t, json.Unmarshal(tc.events["Transfer"], &event))
	require.Equal(t, "0x0", event.From)
	require.Equal(t, chaincode.ImporterOrgMSP, event.To)
	require.Equal(t, int64(100), event.Amount)
	require.Equal(t, "MINT", event.Reference)
	require.Equal(t, txTime, event.CreatedAt)
}

func TestMintRejectsUnauthorizedCaller(t *testing.T) {
	tc := newTokenTestContext("ExporterOrgMSP")

	err := (&chaincode.SmartContract{}).Mint(tc.ctx, 100)
	require.EqualError(t, err, "access denied: expected ImporterOrgMSP, got ExporterOrgMSP")
}

func TestMintRejectsNonPositiveAmount(t *testing.T) {
	tc := newTokenTestContext(chaincode.ImporterOrgMSP)

	err := (&chaincode.SmartContract{}).Mint(tc.ctx, 0)
	require.EqualError(t, err, "amount must be greater than zero")
}

func TestTransferMovesBalanceFromCallerToRecipient(t *testing.T) {
	tc := newTokenTestContext(chaincode.ImporterOrgMSP)
	tc.state["balance:ImporterOrgMSP"] = []byte("100")
	tc.state["balance:IssuingBankOrgMSP"] = []byte("10")

	err := (&chaincode.SmartContract{}).Transfer(tc.ctx, "IssuingBankOrgMSP", 40, "FUND-LC001")
	require.NoError(t, err)

	require.Equal(t, "60", string(tc.state["balance:ImporterOrgMSP"]))
	require.Equal(t, "50", string(tc.state["balance:IssuingBankOrgMSP"]))

	var event chaincode.TransferEvent
	require.NoError(t, json.Unmarshal(tc.events["Transfer"], &event))
	require.Equal(t, chaincode.ImporterOrgMSP, event.From)
	require.Equal(t, "IssuingBankOrgMSP", event.To)
	require.Equal(t, int64(40), event.Amount)
	require.Equal(t, "FUND-LC001", event.Reference)
	require.Equal(t, txTime, event.CreatedAt)
}

func TestTransferRejectsMissingRecipient(t *testing.T) {
	tc := newTokenTestContext(chaincode.ImporterOrgMSP)

	err := (&chaincode.SmartContract{}).Transfer(tc.ctx, "", 1, "FUND-LC001")
	require.EqualError(t, err, "to account is required")
}

func TestTransferRejectsNonPositiveAmount(t *testing.T) {
	tc := newTokenTestContext(chaincode.ImporterOrgMSP)

	err := (&chaincode.SmartContract{}).Transfer(tc.ctx, "IssuingBankOrgMSP", 0, "FUND-LC001")
	require.EqualError(t, err, "amount must be greater than zero")
}

func TestTransferRejectsSelfTransfer(t *testing.T) {
	tc := newTokenTestContext(chaincode.ImporterOrgMSP)

	err := (&chaincode.SmartContract{}).Transfer(tc.ctx, chaincode.ImporterOrgMSP, 1, "SELF")
	require.EqualError(t, err, "cannot self-transfer")
}

func TestTransferRejectsInsufficientBalance(t *testing.T) {
	tc := newTokenTestContext(chaincode.ImporterOrgMSP)
	tc.state["balance:ImporterOrgMSP"] = []byte("39")

	err := (&chaincode.SmartContract{}).Transfer(tc.ctx, "IssuingBankOrgMSP", 40, "FUND-LC001")
	require.EqualError(t, err, "insufficient balance for ImporterOrgMSP: have 39, need 40")
}

func TestBalanceOfAndTotalSupplyReturnZeroForMissingState(t *testing.T) {
	tc := newTokenTestContext(chaincode.ImporterOrgMSP)
	contract := &chaincode.SmartContract{}

	balance, err := contract.BalanceOf(tc.ctx, chaincode.ImporterOrgMSP)
	require.NoError(t, err)
	require.Equal(t, int64(0), balance)

	supply, err := contract.TotalSupply(tc.ctx)
	require.NoError(t, err)
	require.Equal(t, int64(0), supply)
}

func TestBalanceOfReturnsExistingBalance(t *testing.T) {
	tc := newTokenTestContext(chaincode.ImporterOrgMSP)
	tc.state["balance:ExporterOrgMSP"] = []byte("75")

	balance, err := (&chaincode.SmartContract{}).BalanceOf(tc.ctx, "ExporterOrgMSP")
	require.NoError(t, err)
	require.Equal(t, int64(75), balance)
}

func TestBalanceOfRejectsMissingAccount(t *testing.T) {
	tc := newTokenTestContext(chaincode.ImporterOrgMSP)

	_, err := (&chaincode.SmartContract{}).BalanceOf(tc.ctx, "")
	require.EqualError(t, err, "account is required")
}

func TestBalanceOfRejectsInvalidState(t *testing.T) {
	tc := newTokenTestContext(chaincode.ImporterOrgMSP)
	tc.state["balance:ExporterOrgMSP"] = []byte("not-a-number")

	_, err := (&chaincode.SmartContract{}).BalanceOf(tc.ctx, "ExporterOrgMSP")
	require.Error(t, err)
}

func TestTotalSupplyReturnsExistingSupply(t *testing.T) {
	tc := newTokenTestContext(chaincode.ImporterOrgMSP)
	tc.state[totalSupplyKey] = []byte("250")

	supply, err := (&chaincode.SmartContract{}).TotalSupply(tc.ctx)
	require.NoError(t, err)
	require.Equal(t, int64(250), supply)
}

func TestTotalSupplyRejectsInvalidState(t *testing.T) {
	tc := newTokenTestContext(chaincode.ImporterOrgMSP)
	tc.state[totalSupplyKey] = []byte("not-a-number")

	_, err := (&chaincode.SmartContract{}).TotalSupply(tc.ctx)
	require.Error(t, err)
}
