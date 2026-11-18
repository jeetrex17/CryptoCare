package main

import (
	"cryptocare-demo/internal/fabriccontract"
	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"log"
	"net"
	"os"
)

func main() {
	address := os.Getenv("CHAINCODE_ADDRESS")
	host, _, err := net.SplitHostPort(address)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		log.Fatal("development chaincode service must bind loopback")
	}
	id := os.Getenv("CHAINCODE_ID")
	if id == "" {
		log.Fatal("CHAINCODE_ID required")
	}
	server := shim.ChaincodeServer{CCID: id, Address: address, CC: &fabriccontract.Chaincode{}, TLSProps: shim.TLSProperties{Disabled: true}}
	if err := server.Start(); err != nil {
		log.Fatal(err)
	}
}
