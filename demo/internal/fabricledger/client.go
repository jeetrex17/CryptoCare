// Package fabricledger connects to the real Fabric Gateway. There is no local
// success fallback: reads compare the separately committed organization peers.
package fabricledger

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/x509"
	"cryptocare-demo/internal/fabricmodel"
	"encoding/asn1"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-gateway/pkg/identity"
	common "github.com/hyperledger/fabric-protos-go-apiv2/common"
	msp "github.com/hyperledger/fabric-protos-go-apiv2/msp"
	pb "github.com/hyperledger/fabric-protos-go-apiv2/peer"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/protobuf/proto"
	"math/big"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

var ErrUnavailable = errors.New("Fabric unavailable or committed state does not agree; no local fallback")
var ErrNotFound = errors.New("Fabric dataset not initialized")

type Peer struct {
	Name       string `json:"name"`
	Address    string `json:"address"`
	TLSRoot    string `json:"tls_root"`
	ServerName string `json:"server_name"`
}
type Identity struct {
	MSP         string `json:"msp"`
	Certificate string `json:"certificate"`
	PrivateKey  string `json:"private_key"`
}
type Config struct {
	Channel          string              `json:"channel"`
	Chaincode        string              `json:"chaincode"`
	Peers            []Peer              `json:"peers"`
	Identities       map[string]Identity `json:"identities"`
	EndorsementRoots map[string]string   `json:"endorsement_roots"`
}
type Receipt struct {
	Adapter           string   `json:"adapter"`
	Channel           string   `json:"channel"`
	TransactionID     string   `json:"transaction_id"`
	BlockNumber       uint64   `json:"block_number"`
	BlockHash         string   `json:"block_hash"`
	PreviousBlockHash string   `json:"previous_block_hash"`
	Endorsers         []string `json:"endorsing_msps"`
	Valid             bool     `json:"valid"`
}
type Client struct {
	config   Config
	conns    []*grpc.ClientConn
	gateways map[string]*client.Gateway
	readers  []*client.Gateway
	mu       sync.Mutex
	receipts map[string]Receipt
	roots    map[string]*x509.CertPool
}

func Open(path string) (*Client, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var conf Config
	if err = json.Unmarshal(b, &conf); err != nil {
		return nil, err
	}
	if conf.Channel == "" || conf.Chaincode == "" || len(conf.Peers) != 3 {
		return nil, errors.New("three Fabric organization peers required")
	}
	c := &Client{config: conf, gateways: map[string]*client.Gateway{}, receipts: map[string]Receipt{}, roots: map[string]*x509.CertPool{}}
	for msp, path := range conf.EndorsementRoots {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(b) {
			return nil, errors.New("invalid endorsement CA")
		}
		c.roots[msp] = pool
	}
	if c.roots["CareMSP"] == nil || c.roots["OversightMSP"] == nil {
		return nil, errors.New("endorsement trust roots required")
	}
	for _, peer := range conf.Peers {
		host, _, err := net.SplitHostPort(peer.Address)
		if err != nil || !net.ParseIP(host).IsLoopback() {
			c.Close()
			return nil, errors.New("development peer endpoints must be loopback")
		}
		root, err := os.ReadFile(peer.TLSRoot)
		if err != nil {
			c.Close()
			return nil, err
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(root) {
			c.Close()
			return nil, errors.New("invalid peer TLS root")
		}
		conn, err := grpc.NewClient(peer.Address, grpc.WithTransportCredentials(credentials.NewClientTLSFromCert(pool, peer.ServerName)))
		if err != nil {
			c.Close()
			return nil, err
		}
		c.conns = append(c.conns, conn)
	}
	for name, id := range conf.Identities {
		g, err := connect(id, c.conns[0])
		if err != nil {
			c.Close()
			return nil, err
		}
		c.gateways[name] = g
	}
	admin, ok := conf.Identities["migration-admin"]
	if !ok {
		c.Close()
		return nil, errors.New("migration-admin identity missing")
	}
	for _, conn := range c.conns {
		g, err := connect(admin, conn)
		if err != nil {
			c.Close()
			return nil, err
		}
		c.readers = append(c.readers, g)
	}
	for _, a := range fabricmodel.Accounts {
		if c.gateways[a.Name] == nil {
			c.Close()
			return nil, fmt.Errorf("missing fixture identity %s", a.Name)
		}
	}
	return c, nil
}
func connect(conf Identity, conn *grpc.ClientConn) (*client.Gateway, error) {
	b, err := os.ReadFile(conf.Certificate)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return nil, errors.New("certificate PEM required")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, err
	}
	id, err := identity.NewX509Identity(conf.MSP, cert)
	if err != nil {
		return nil, err
	}
	b, err = os.ReadFile(conf.PrivateKey)
	if err != nil {
		return nil, err
	}
	key, err := identity.PrivateKeyFromPEM(b)
	if err != nil {
		return nil, err
	}
	sign, err := identity.NewPrivateKeySign(key)
	if err != nil {
		return nil, err
	}
	return client.Connect(id, client.WithSign(sign), client.WithClientConnection(conn), client.WithEvaluateTimeout(4*time.Second), client.WithEndorseTimeout(8*time.Second), client.WithSubmitTimeout(5*time.Second), client.WithCommitStatusTimeout(10*time.Second))
}
func (c *Client) Close() {
	for _, g := range c.gateways {
		g.Close()
	}
	for _, g := range c.readers {
		g.Close()
	}
	for _, conn := range c.conns {
		conn.Close()
	}
}
func (c *Client) contract(g *client.Gateway) *client.Contract {
	return g.GetNetwork(c.config.Channel).GetContract(c.config.Chaincode)
}
func missing(err error) bool { return strings.Contains(fmt.Sprint(err), "DATASET_NOT_FOUND") }
func (c *Client) Read(dataset string) (fabricmodel.State, error) {
	for attempt := 0; attempt < 6; attempt++ {
		var canonical []byte
		notFound := 0
		var s fabricmodel.State
		agree := true
		for _, g := range c.readers {
			b, err := c.contract(g).EvaluateTransaction("Read", dataset)
			if err != nil {
				if missing(err) {
					notFound++
					continue
				}
				return s, fmt.Errorf("%w: peer query failed", ErrUnavailable)
			}
			if canonical == nil {
				canonical = b
			} else if string(canonical) != string(b) {
				agree = false
			}
		}
		if notFound == len(c.readers) {
			return s, ErrNotFound
		}
		if notFound > 0 {
			agree = false
		}
		if agree && len(canonical) > 0 {
			if err := json.Unmarshal(canonical, &s); err != nil {
				return s, ErrUnavailable
			}
			if err := fabricmodel.Validate(s); err != nil {
				return s, ErrUnavailable
			}
			return s, nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fabricmodel.State{}, fmt.Errorf("%w: organization peers have not converged", ErrUnavailable)
}
func (c *Client) Initialize(s fabricmodel.State) (fabricmodel.State, error) {
	b, _ := json.Marshal(s)
	_, err := c.contract(c.gateways["migration-admin"]).Submit("InitializeDataset", client.WithArguments(string(b)))
	head, check := c.Read(s.Dataset)
	if check == nil && head.SnapshotHash == s.SnapshotHash && fabricmodel.SameProjection(head, s) {
		return head, nil
	}
	if err != nil {
		return head, fmt.Errorf("%w: checkpoint not confirmed", ErrUnavailable)
	}
	if check != nil {
		return head, check
	}
	return head, fmt.Errorf("%w: unexpected checkpoint head", ErrUnavailable)
}
func (c *Client) Commit(command fabricmodel.Command, account string) (fabricmodel.State, error) {
	g := c.gateways[account]
	if g == nil {
		return fabricmodel.State{}, errors.New("unregistered signing identity")
	}
	b, _ := json.Marshal(command)
	_, err := c.contract(g).Submit("Apply", client.WithArguments(string(b)))
	head, check := c.Read(command.Dataset)
	if check == nil && head.Version == command.ExpectedVersion+1 && head.SnapshotHash == command.SnapshotHash {
		return head, nil
	}
	if err != nil {
		return head, fmt.Errorf("%w: transaction was rejected or its commit is unconfirmed", ErrUnavailable)
	}
	if check != nil {
		return head, check
	}
	return head, fmt.Errorf("%w: unexpected committed head", ErrUnavailable)
}
func (c *Client) History(dataset string) ([]fabricmodel.Event, error) {
	if _, err := c.Read(dataset); err != nil {
		return nil, err
	}
	var canonical []byte
	for _, g := range c.readers {
		b, err := c.contract(g).EvaluateTransaction("History", dataset)
		if err != nil {
			return nil, ErrUnavailable
		}
		if canonical == nil {
			canonical = b
		} else if string(b) != string(canonical) {
			return nil, ErrUnavailable
		}
	}
	var events []fabricmodel.Event
	err := json.Unmarshal(canonical, &events)
	return events, err
}
func (c *Client) Receipt(txID string) (Receipt, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r, ok := c.receipts[txID]; ok {
		return r, nil
	}
	var reference *common.Block
	var headerHash string
	for _, g := range c.readers {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		b, err := g.GetNetwork(c.config.Channel).GetContract("qscc").EvaluateWithContext(ctx, "GetBlockByTxID", client.WithArguments(c.config.Channel, txID))
		cancel()
		if err != nil {
			return Receipt{}, ErrUnavailable
		}
		var block common.Block
		if proto.Unmarshal(b, &block) != nil || block.Header == nil || block.Metadata == nil || block.Data == nil || len(block.Metadata.Metadata) <= int(common.BlockMetadataIndex_TRANSACTIONS_FILTER) {
			return Receipt{}, ErrUnavailable
		}
		if block.Data == nil || fabricmodel.Hash(bytes.Join(block.Data.Data, nil)) != hex.EncodeToString(block.Header.DataHash) {
			return Receipt{}, ErrUnavailable
		}
		header, _ := asn1.Marshal(struct {
			Number                 *big.Int
			PreviousHash, DataHash []byte
		}{new(big.Int).SetUint64(block.Header.Number), block.Header.PreviousHash, block.Header.DataHash})
		hash := fabricmodel.Hash(header)
		if reference == nil {
			reference = &block
			headerHash = hash
		} else if hash != headerHash {
			return Receipt{}, ErrUnavailable
		}
	}
	r := Receipt{Adapter: "hyperledger-fabric", Channel: c.config.Channel, TransactionID: txID, BlockNumber: reference.Header.Number, BlockHash: headerHash, PreviousBlockHash: hex.EncodeToString(reference.Header.PreviousHash)}
	if reference.Data == nil || reference.Metadata == nil || len(reference.Metadata.Metadata) <= int(common.BlockMetadataIndex_TRANSACTIONS_FILTER) {
		return r, ErrUnavailable
	}
	found := false
	endorsers := map[string]bool{}
	for index, raw := range reference.Data.Data {
		var env common.Envelope
		var payload common.Payload
		var header common.ChannelHeader
		if proto.Unmarshal(raw, &env) != nil || proto.Unmarshal(env.Payload, &payload) != nil || payload.Header == nil || proto.Unmarshal(payload.Header.ChannelHeader, &header) != nil {
			return r, ErrUnavailable
		}
		if header.TxId != txID {
			continue
		}
		found = true
		filter := reference.Metadata.Metadata[common.BlockMetadataIndex_TRANSACTIONS_FILTER]
		if index >= len(filter) || filter[index] != byte(pb.TxValidationCode_VALID) {
			return r, errors.New("Fabric transaction was not valid")
		}
		var transaction pb.Transaction
		if proto.Unmarshal(payload.Data, &transaction) != nil {
			return r, ErrUnavailable
		}
		for _, action := range transaction.Actions {
			var cap pb.ChaincodeActionPayload
			if proto.Unmarshal(action.Payload, &cap) != nil || cap.Action == nil {
				return r, ErrUnavailable
			}
			for _, endorsement := range cap.Action.Endorsements {
				var sid msp.SerializedIdentity
				if proto.Unmarshal(endorsement.Endorser, &sid) != nil {
					return r, ErrUnavailable
				}
				pemBlock, _ := pem.Decode(sid.IdBytes)
				if pemBlock == nil {
					return r, ErrUnavailable
				}
				cert, err := x509.ParseCertificate(pemBlock.Bytes)
				if err != nil {
					return r, ErrUnavailable
				}
				roots := c.roots[sid.Mspid]
				if roots == nil {
					return r, ErrUnavailable
				}
				if _, err := cert.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}}); err != nil {
					return r, ErrUnavailable
				}
				message := append(append([]byte{}, cap.Action.ProposalResponsePayload...), endorsement.Endorser...)
				hashHex := fabricmodel.Hash(message)
				hash, _ := hex.DecodeString(hashHex)
				switch key := cert.PublicKey.(type) {
				case *ecdsa.PublicKey:
					if !ecdsa.VerifyASN1(key, hash, endorsement.Signature) {
						return r, ErrUnavailable
					}
				case *rsa.PublicKey:
					if rsa.VerifyPKCS1v15(key, crypto.SHA256, hash, endorsement.Signature) != nil {
						return r, ErrUnavailable
					}
				default:
					return r, ErrUnavailable
				}
				endorsers[sid.Mspid] = true
			}
		}
	}
	if !found || !endorsers["CareMSP"] || !endorsers["OversightMSP"] {
		return r, errors.New("required Fabric endorsements missing")
	}
	for msp := range endorsers {
		r.Endorsers = append(r.Endorsers, msp)
	}
	sort.Strings(r.Endorsers)
	r.Valid = true
	c.receipts[txID] = r
	return r, nil
}
