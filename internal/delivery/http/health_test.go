package http_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	delivery "github.com/Dmitrygosu/wallet-core/internal/delivery/http"
)

type pinger struct{ err error }

func (p pinger) Ping(context.Context) error { return p.err }

func TestHealthProbes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := map[string]struct {
		db        pinger
		wantReady int
	}{
		"database reachable": {db: pinger{}, wantReady: http.StatusOK},
		"database down":      {db: pinger{err: errors.New("connection refused")}, wantReady: http.StatusServiceUnavailable},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := gin.New()
			delivery.RegisterHealthRoutes(r, tc.db)

			assert.Equal(t, http.StatusOK, call(r, http.MethodGet, "/healthz", "", "").Code, "liveness ignores dependencies")
			assert.Equal(t, tc.wantReady, call(r, http.MethodGet, "/readyz", "", "").Code)
		})
	}
}
