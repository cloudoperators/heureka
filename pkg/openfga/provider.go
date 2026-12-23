// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package openfga

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/cloudoperators/heureka/pkg/util"

	openfgarun "github.com/openfga/openfga/cmd/run"
	"github.com/openfga/openfga/pkg/logger"
	serverconfig "github.com/openfga/openfga/pkg/server/config"
)

type Provider struct {
	host string
	port int

	cancel context.CancelFunc
	errCh  chan error
}

func NewProvider() *Provider {
	return &Provider{
		host: "127.0.0.1",
		port: util.GetRandomFreePortInt(),
	}
}

func (p *Provider) URL() string {
	return fmt.Sprintf("http://%s:%d", p.host, p.port)
}

func (p *Provider) Start() error {
	if p.cancel != nil {
		return fmt.Errorf("OpenFGA provider already started")
	}

	cfg := serverconfig.DefaultConfig()

	cfg.Datastore.Engine = "memory"
	cfg.HTTP.Enabled = true
	cfg.HTTP.Addr = fmt.Sprintf("%s:%d", p.host, p.port)

	cfg.Authn.Method = "none"
	cfg.Playground.Enabled = false
	cfg.Metrics.Enabled = false
	cfg.Profiler.Enabled = false

	ctx, cancel := context.WithCancel(context.Background())

	p.cancel = cancel
	p.errCh = make(chan error, 1)

	srv := &openfgarun.ServerContext{
		Logger: logger.NewNoopLogger(),
	}

	go func() {
		p.errCh <- srv.Run(ctx, cfg)
	}()

	if err := p.waitUntilReady(15 * time.Second); err != nil {
		cancel()
		p.cancel = nil

		return err
	}

	return nil
}

func (p *Provider) Stop() error {
	if p.cancel == nil {
		return nil
	}

	p.cancel()
	p.cancel = nil

	select {
	case err := <-p.errCh:
		return err
	case <-time.After(10 * time.Second):
		return fmt.Errorf("OpenFGA shutdown timed out")
	}
}

func (p *Provider) waitUntilReady(timeout time.Duration) error {
	client := &http.Client{
		Timeout: time.Second,
	}

	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		select {
		case err := <-p.errCh:
			return fmt.Errorf("OpenFGA startup failed: %w", err)
		default:
		}

		resp, err := client.Get(p.URL() + "/healthz")
		if err == nil {
			if resp.Body.Close() != nil {
				return fmt.Errorf("OpenFGA closing error")
			}

			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}

		time.Sleep(100 * time.Millisecond)
	}

	return fmt.Errorf("OpenFGA startup timed out")
}
