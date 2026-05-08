package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-gateway/pkg/identity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// Necessary names
const (
	channelName = "lcchannel"
	lcCC        = "lc"
	tokenCC     = "token"
)

// Organization config
type orgConfig struct {
	MSPID    string
	Domain   string
	PeerHost string
	PeerPort string
}

// Main app config
type app struct {
	projectRoot string
	orgs        map[string]orgConfig
	passwords   map[string]string
	secret      []byte
	mu          sync.Mutex
	gateways    map[string]*client.Gateway
	conns       map[string]*grpc.ClientConn
}

// Request login body
type loginRequest struct {
	Actor    string `json:"actor"`
	Password string `json:"password"`
}

// Token payload
type tokenPayload struct {
	Actor string `json:"actor"`
	Exp   int64  `json:"exp"`
}

// Request create LC body
type lcCreateRequest struct {
	ID                   string `json:"id"`
	GoodsDescriptionHash string `json:"goodsDescriptionHash"`
	Amount               int64  `json:"amount"`
}

// Request id body
type idRequest struct {
	ID string `json:"id"`
}

// Request submit documents body
type submitDocumentsRequest struct {
	ID            string `json:"id"`
	DocumentsHash string `json:"documentsHash"`
}

// Request reject documents body
type rejectDocumentsRequest struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// Request mint body
type mintRequest struct {
	Amount int64 `json:"amount"`
}

func main() {
	// Find project rôt
	projectRoot, err := findProjectRoot()
	if err != nil {
		log.Fatal(err)
	}

	// Initialize app config
	a := &app{
		projectRoot: projectRoot,
		orgs: map[string]orgConfig{
			"importer":     {MSPID: "ImporterOrgMSP", Domain: "importer.lc.com", PeerHost: "peer0.importer.lc.com", PeerPort: "7051"},
			"exporter":     {MSPID: "ExporterOrgMSP", Domain: "exporter.lc.com", PeerHost: "peer0.exporter.lc.com", PeerPort: "8051"},
			"issuingbank":  {MSPID: "IssuingBankOrgMSP", Domain: "issuingbank.lc.com", PeerHost: "peer0.issuingbank.lc.com", PeerPort: "9051"},
			"advisingbank": {MSPID: "AdvisingBankOrgMSP", Domain: "advisingbank.lc.com", PeerHost: "peer0.advisingbank.lc.com", PeerPort: "10051"},
		},
		passwords: map[string]string{
			"importer":     "importerpw",
			"exporter":     "exporterpw",
			"issuingbank":  "issuingbankpw",
			"advisingbank": "advisingbankpw",
		},
		secret:   []byte("hyperledger-fabric-lc-system-dev-secret"),
		gateways: map[string]*client.Gateway{},
		conns:    map[string]*grpc.ClientConn{},
	}

	// HTTP request router
	mux := http.NewServeMux()

	// Endpoint health check
	mux.HandleFunc("GET /health", a.health)

	// Endpoint login
	mux.HandleFunc("POST /auth/login", a.login)

	// Endpoint LC query using id
	mux.HandleFunc("GET /lc", a.getLC)

	// Endpoint all LCs query
	mux.HandleFunc("GET /lcs", a.getLCs)

	// Endpoint balances fetching
	mux.HandleFunc("GET /balances", a.getBalances)

	// Endpoint token minting
	mux.HandleFunc("POST /token/mint", a.mint)

	// Endpoints for core LC chaincode operations
	mux.HandleFunc("POST /lc/create", a.createLC)
	mux.HandleFunc("POST /lc/issue", a.issueLC)
	mux.HandleFunc("POST /lc/advise", a.adviseLC)
	mux.HandleFunc("POST /lc/confirm", a.confirmLC)
	mux.HandleFunc("POST /lc/submit-documents", a.submitDocuments)
	mux.HandleFunc("POST /lc/advise-documents", a.adviseDocuments)
	mux.HandleFunc("POST /lc/accept-documents", a.acceptDocuments)
	mux.HandleFunc("POST /lc/reject-documents", a.rejectDocuments)

	// Start HTTP server with CORS middleware
	addr := ":8080"
	log.Printf("LC API listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, withCORS(mux)))
}

// Health check endpoint handler
func (a *app) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Login endpoint handler
func (a *app) login(w http.ResponseWriter, r *http.Request) {
	// Parse body
	var req loginRequest
	if !decodeBody(w, r, &req) {
		return
	}

	// Check actor & password
	actor := strings.TrimSpace(req.Actor)
	password, ok := a.passwords[actor]
	if !ok || req.Password != password {
		writeError(w, http.StatusUnauthorized, "invalid actor or password")
		return
	}

	// Create expiration time
	expiresAt := time.Now().Add(8 * time.Hour).Unix()
	token, err := a.signToken(tokenPayload{Actor: actor, Exp: expiresAt})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Return success response
	writeJSON(w, http.StatusOK, map[string]any{
		"actor":     actor,
		"expiresAt": expiresAt,
		"token":     token,
	})
}

// LC query using id endpoint handler
func (a *app) getLC(w http.ResponseWriter, r *http.Request) {
	// Check permission
	actor, ok := a.requireActor(w, r, "importer", "exporter", "issuingbank", "advisingbank")
	if !ok {
		return
	}

	// Get query param
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "id query parameter is required")
		return
	}

	// Query Fabric chaincode
	result, err := a.evaluate(r.Context(), actor, lcCC, "GetLC", id)

	// Return result
	writeFabricResult(w, result, err)
}

// All LCs query endpoint handler
func (a *app) getLCs(w http.ResponseWriter, r *http.Request) {
	// Check permission
	actor, ok := a.requireActor(w, r, "importer", "exporter", "issuingbank", "advisingbank")
	if !ok {
		return
	}

	// Query Fabric chaincode
	result, err := a.evaluate(r.Context(), actor, lcCC, "GetAllLCs")

	// Return result
	writeFabricResult(w, result, err)
}

// Balances fetching endpoint handler
func (a *app) getBalances(w http.ResponseWriter, r *http.Request) {
	// Check permission
	actor, ok := a.requireActor(w, r, "importer", "exporter", "issuingbank", "advisingbank")
	if !ok {
		return
	}

	contract, err := a.contract(actor, tokenCC)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Fetch balances
	accounts := []string{"ImporterOrgMSP", "IssuingBankOrgMSP", "ExporterOrgMSP"}
	balances := make(map[string]int64, len(accounts))
	for _, account := range accounts {
		result, err := contract.EvaluateTransaction("BalanceOf", account)
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		balance, err := strconv.ParseInt(string(result), 10, 64)
		if err != nil {
			writeError(w, http.StatusBadGateway, fmt.Sprintf("invalid balance for %s: %v", account, err))
			return
		}
		balances[account] = balance
	}

	// Return
	writeJSON(w, http.StatusOK, map[string]any{
		"balances": balances,
	})
}

// Token minting endpoint handler
func (a *app) mint(w http.ResponseWriter, r *http.Request) {
	// Check permission
	actor, ok := a.requireActor(w, r, "importer")
	if !ok {
		return
	}

	var req mintRequest
	if !decodeBody(w, r, &req) {
		return
	}

	// Submit transaction
	result, err := a.submit(r.Context(), actor, tokenCC, "Mint", strconv.FormatInt(req.Amount, 10))

	// Return
	writeSubmitResult(w, result, err)
}

// LC create endpoint handler
func (a *app) createLC(w http.ResponseWriter, r *http.Request) {
	// Check permission
	actor, ok := a.requireActor(w, r, "importer")
	if !ok {
		return
	}

	var req lcCreateRequest
	if !decodeBody(w, r, &req) {
		return
	}

	// Submit transaction
	result, err := a.submit(r.Context(), actor, lcCC, "CreateLC", req.ID, req.GoodsDescriptionHash, strconv.FormatInt(req.Amount, 10))

	// Return
	writeSubmitResult(w, result, err)
}

// LC issue endpoint handler
func (a *app) issueLC(w http.ResponseWriter, r *http.Request) {
	a.submitID(w, r, "IssueLC", "issuingbank")
}

// LC advise endpoint handler
func (a *app) adviseLC(w http.ResponseWriter, r *http.Request) {
	a.submitID(w, r, "AdviseLC", "advisingbank")
}

// LC confirm endpoint handler
func (a *app) confirmLC(w http.ResponseWriter, r *http.Request) {
	a.submitID(w, r, "ConfirmLC", "exporter")
}

// LC advise documents endpoint handler
func (a *app) adviseDocuments(w http.ResponseWriter, r *http.Request) {
	a.submitID(w, r, "AdviseDocuments", "advisingbank")
}

// LC accept documents endpoint handler
func (a *app) acceptDocuments(w http.ResponseWriter, r *http.Request) {
	a.submitID(w, r, "AcceptDocuments", "issuingbank")
}

// LC submit documents endpoint handler
func (a *app) submitDocuments(w http.ResponseWriter, r *http.Request) {
	// Check permission
	actor, ok := a.requireActor(w, r, "exporter")
	if !ok {
		return
	}

	var req submitDocumentsRequest
	if !decodeBody(w, r, &req) {
		return
	}

	// Submit transaction
	result, err := a.submit(r.Context(), actor, lcCC, "SubmitDocuments", req.ID, req.DocumentsHash)

	// Return
	writeSubmitResult(w, result, err)
}

// LC reject documents endpoint handler
func (a *app) rejectDocuments(w http.ResponseWriter, r *http.Request) {
	// Check permission
	actor, ok := a.requireActor(w, r, "advisingbank", "issuingbank")
	if !ok {
		return
	}

	var req rejectDocumentsRequest
	if !decodeBody(w, r, &req) {
		return
	}

	// Submit transaction
	result, err := a.submit(r.Context(), actor, lcCC, "RejectDocuments", req.ID, req.Reason)

	// Return
	writeSubmitResult(w, result, err)
}

// Helper for submitting id txs
func (a *app) submitID(w http.ResponseWriter, r *http.Request, fn string, allowedActor string) {
	// Check permission
	actor, ok := a.requireActor(w, r, allowedActor)
	if !ok {
		return
	}

	var req idRequest
	if !decodeBody(w, r, &req) {
		return
	}

	// Submit transaction
	result, err := a.submit(r.Context(), actor, lcCC, fn, req.ID)

	// Return
	writeSubmitResult(w, result, err)
}

// Check permission
func (a *app) requireActor(w http.ResponseWriter, r *http.Request, allowed ...string) (string, bool) {
	// Get actor from request token
	actor, err := a.actorFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return "", false
	}

	// Handle permission
	for _, allowedActor := range allowed {
		if actor == allowedActor {
			return actor, true
		}
	}
	writeError(w, http.StatusForbidden, fmt.Sprintf("%s cannot call this endpoint", actor))
	return "", false
}

// Retrieve actor from request
func (a *app) actorFromRequest(r *http.Request) (string, error) {
	// Read header
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(auth, "Bearer ") {
		return "", errors.New("Bearer token is required")
	}

	// Verify token
	payload, err := a.verifyToken(strings.TrimSpace(strings.TrimPrefix(auth, "Bearer ")))
	if err != nil {
		return "", err
	}
	if _, ok := a.orgs[payload.Actor]; !ok {
		return "", fmt.Errorf("unknown actor %q", payload.Actor)
	}

	// Return actor
	return payload.Actor, nil
}

// Create token when successfully login
func (a *app) signToken(payload tokenPayload) (string, error) {
	// Convert to JSON
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	// Encode payload
	payloadPart := base64.RawURLEncoding.EncodeToString(payloadJSON)

	// Create signature
	signature := a.tokenSignature(payloadPart)

	// Return token
	return payloadPart + "." + signature, nil
}

// Verify token from request
func (a *app) verifyToken(token string) (tokenPayload, error) {
	// Split token
	// Valid token has 2 parts: payload.signature
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return tokenPayload{}, errors.New("invalid token")
	}

	// Recompute signature from payload and compare
	expected := a.tokenSignature(parts[0])
	if !hmac.Equal([]byte(parts[1]), []byte(expected)) {
		return tokenPayload{}, errors.New("invalid token signature")
	}

	// Decode payload
	payloadJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return tokenPayload{}, errors.New("invalid token payload")
	}
	var payload tokenPayload
	if err := json.Unmarshal(payloadJSON, &payload); err != nil {
		return tokenPayload{}, errors.New("invalid token payload")
	}

	// Verify expiration time
	if time.Now().Unix() >= payload.Exp {
		return tokenPayload{}, errors.New("token expired")
	}

	// Return payload
	return payload, nil
}

// Create signature from payload
func (a *app) tokenSignature(payloadPart string) string {
	mac := hmac.New(sha256.New, a.secret)
	_, _ = mac.Write([]byte(payloadPart))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Helper for querying Fabric chaincode
func (a *app) evaluate(_ context.Context, orgName string, chaincode string, fn string, args ...string) ([]byte, error) {
	contract, err := a.contract(orgName, chaincode)
	if err != nil {
		return nil, err
	}
	return contract.EvaluateTransaction(fn, args...)
}

// Helper for submitting transaction
func (a *app) submit(_ context.Context, orgName string, chaincode string, fn string, args ...string) ([]byte, error) {
	contract, err := a.contract(orgName, chaincode)
	if err != nil {
		return nil, err
	}
	return contract.SubmitTransaction(fn, args...)
}

// Helper to prepare for chaincode calling
func (a *app) contract(orgName string, chaincode string) (*client.Contract, error) {
	gw, err := a.gateway(orgName)
	if err != nil {
		return nil, err
	}
	return gw.GetNetwork(channelName).GetContract(chaincode), nil
}

// Helper to connect to Fabric Gateway once per org
func (a *app) gateway(orgName string) (*client.Gateway, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	// Check gateway existence
	if gw, ok := a.gateways[orgName]; ok {
		return gw, nil
	}

	org, ok := a.orgs[orgName]
	if !ok {
		return nil, fmt.Errorf("unknown org %q", orgName)
	}

	// Create gRPC connection to peer
	conn, err := a.grpcConnection(org)
	if err != nil {
		return nil, err
	}

	// Load identity cert (X.509)
	id, err := a.identity(org)
	if err != nil {
		conn.Close()
		return nil, err
	}

	// Load private key for signing
	sign, err := a.signer(org)
	if err != nil {
		conn.Close()
		return nil, err
	}

	// Connect to Fabric Gateway
	gw, err := client.Connect(
		id,
		client.WithSign(sign),
		client.WithClientConnection(conn),
		client.WithEvaluateTimeout(30*time.Second),
		client.WithEndorseTimeout(1*time.Minute),
		client.WithSubmitTimeout(30*time.Second),
		client.WithCommitStatusTimeout(2*time.Minute),
	)
	if err != nil {
		conn.Close()
		return nil, err
	}

	a.gateways[orgName] = gw
	a.conns[orgName] = conn
	return gw, nil
}

// Create gRPC connection to peer
func (a *app) grpcConnection(org orgConfig) (*grpc.ClientConn, error) {
	// Build path to peer TLS CA cert
	tlsCertPath := filepath.Join(a.peerOrgDir(org), "peers", org.PeerHost, "tls", "ca.crt")

	// Read TLS cert from file
	tlsCert, err := os.ReadFile(tlsCertPath)
	if err != nil {
		return nil, fmt.Errorf("read peer TLS cert: %w", err)
	}

	// Create cert pool for client to trust the TLS cert
	certPool := x509.NewCertPool()
	if ok := certPool.AppendCertsFromPEM(tlsCert); !ok {
		return nil, errors.New("failed to add peer TLS cert to cert pool")
	}

	// Create TLS credentials
	creds := credentials.NewClientTLSFromCert(certPool, org.PeerHost)

	// Connect to peer through localhost
	return grpc.NewClient("localhost:"+org.PeerPort, grpc.WithTransportCredentials(creds))
}

// Load user identity certificate
func (a *app) identity(org orgConfig) (*identity.X509Identity, error) {
	// Build path to MSP cert
	certPath, err := firstFile(filepath.Join(a.peerOrgDir(org), "users", "User1@"+org.Domain, "msp", "signcerts"))
	if err != nil {
		return nil, err
	}

	// Read cert
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, fmt.Errorf("read identity cert: %w", err)
	}
	cert, err := identity.CertificateFromPEM(certPEM)
	if err != nil {
		return nil, fmt.Errorf("parse identity cert: %w", err)
	}

	// Return X.509 certificate
	return identity.NewX509Identity(org.MSPID, cert)
}

// Load user private key
func (a *app) signer(org orgConfig) (identity.Sign, error) {
	// Build path to key file
	keyPath, err := firstFile(filepath.Join(a.peerOrgDir(org), "users", "User1@"+org.Domain, "msp", "keystore"))
	if err != nil {
		return nil, err
	}

	// Read key
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("read private key: %w", err)
	}
	privateKey, err := identity.PrivateKeyFromPEM(keyPEM)
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}

	// Return signer function
	return identity.NewPrivateKeySign(privateKey)
}

// Build base path to org crypto material folder
func (a *app) peerOrgDir(org orgConfig) string {
	return filepath.Join(a.projectRoot, "infrastructure", "fabric", "organizations", "peerOrganizations", org.Domain)
}

// Get the first file in folder
func firstFile(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", dir, err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			return filepath.Join(dir, entry.Name()), nil
		}
	}
	return "", fmt.Errorf("no files found in %s", dir)
}

// Find the project root
func findProjectRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "infrastructure", "fabric")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("could not find project root")
		}
		dir = parent
	}
}

// Read JSON request body and parse it to Go struct
func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

// Return Fabric query result to client
func writeFabricResult(w http.ResponseWriter, result []byte, err error) {
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if len(result) == 0 {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(result)
}

// Helper for transaction write
func writeSubmitResult(w http.ResponseWriter, result []byte, err error) {
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": string(result),
	})
}

// Return JSON response to client
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Wrap JSON error response
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// Wrap router using middleware CORS
func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "http://localhost:5173")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type,Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
