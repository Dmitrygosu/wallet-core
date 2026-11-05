// Command devtoken prints a short-lived bearer token for calling wallet-core
// locally. In production tokens come from the identity provider.
//
//	JWT_SECRET=... go run ./cmd/devtoken -owner 550e8400-e29b-41d4-a716-446655440000
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/google/uuid"

	"github.com/Dmitrygosu/wallet-core/internal/auth"
	"github.com/Dmitrygosu/wallet-core/internal/config"
)

func main() {
	ownerFlag := flag.String("owner", "", "wallet owner UUID (a random one if empty)")
	ttl := flag.Duration("ttl", time.Hour, "token lifetime")
	flag.Parse()

	secret := os.Getenv("JWT_SECRET")
	if len(secret) < config.MinJWTSecretLength {
		log.Fatalf("JWT_SECRET must be set and at least %d bytes long", config.MinJWTSecretLength)
	}
	audience := os.Getenv("JWT_AUDIENCE")
	if audience == "" {
		audience = "wallet-core"
	}

	owner := uuid.New()
	if *ownerFlag != "" {
		parsed, err := uuid.Parse(*ownerFlag)
		if err != nil {
			log.Fatalf("invalid -owner: %v", err)
		}
		owner = parsed
	}

	token, err := auth.Issue([]byte(secret), audience, owner, *ttl)
	if err != nil {
		log.Fatalf("sign token: %v", err)
	}
	fmt.Fprintf(os.Stderr, "owner: %s\n", owner)
	fmt.Println(token)
}
