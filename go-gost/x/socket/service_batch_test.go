package socket

import (
	"io"
	"net"
	"strconv"
	"strings"
	"testing"

	corelogger "github.com/go-gost/core/logger"
	"github.com/go-gost/x/config"
	xlogger "github.com/go-gost/x/logger"
	"github.com/go-gost/x/registry"
)

func freeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return p
}

// Plan 399: an AddService batch that fails part-way closes the listeners it
// already parsed — the port is free again for the retry.
func TestCreateServicesFailedBatchFreesPorts(t *testing.T) {
	if corelogger.Default() == nil {
		corelogger.SetDefault(xlogger.NewLogger(xlogger.LevelOption(corelogger.ErrorLevel), xlogger.OutputOption(io.Discard)))
	}
	p := freeTCPPort(t)
	addr := "127.0.0.1:" + strconv.Itoa(p)
	fwd := &config.ForwarderConfig{Nodes: []*config.ForwardNodeConfig{{Name: "t", Addr: "127.0.0.1:9"}}}
	svcs := []config.ServiceConfig{
		{Name: "399_1_1_tcp", Addr: addr, Handler: &config.HandlerConfig{Type: "tcp"}, Listener: &config.ListenerConfig{Type: "tcp"}, Forwarder: fwd},
		// Same TCP address again: its listener cannot bind → the batch fails.
		{Name: "399_1_2_tcp", Addr: addr, Handler: &config.HandlerConfig{Type: "tcp"}, Listener: &config.ListenerConfig{Type: "tcp"}, Forwarder: fwd},
	}
	err := createServices(createServicesRequest{Data: svcs})
	if err == nil || !strings.Contains(err.Error(), "399_1_2_tcp") {
		t.Fatalf("want the second item to fail, got %v", err)
	}
	if registry.ServiceRegistry().IsRegistered("399_1_1_tcp") {
		t.Fatal("first item registered after a failed batch")
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("port still bound after the failed batch: %v", err)
	}
	_ = ln.Close()

	// Duplicate name in the registry (phase 1 "already exists"): items parsed
	// before it are closed too.
	p2 := freeTCPPort(t)
	addr2 := "127.0.0.1:" + strconv.Itoa(p2)
	ok := []config.ServiceConfig{{Name: "399_2_1_tcp", Addr: addr, Handler: &config.HandlerConfig{Type: "tcp"}, Listener: &config.ListenerConfig{Type: "tcp"}, Forwarder: fwd}}
	if err := createServices(createServicesRequest{Data: ok}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if svc := registry.ServiceRegistry().Get("399_2_1_tcp"); svc != nil {
			registry.ServiceRegistry().Unregister("399_2_1_tcp")
			_ = svc.Close()
		}
	})
	batch := []config.ServiceConfig{
		{Name: "399_3_1_tcp", Addr: addr2, Handler: &config.HandlerConfig{Type: "tcp"}, Listener: &config.ListenerConfig{Type: "tcp"}, Forwarder: fwd},
		{Name: "399_2_1_tcp", Addr: addr, Handler: &config.HandlerConfig{Type: "tcp"}, Listener: &config.ListenerConfig{Type: "tcp"}, Forwarder: fwd},
	}
	if err := createServices(createServicesRequest{Data: batch}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("want already exists, got %v", err)
	}
	ln, err = net.Listen("tcp", addr2)
	if err != nil {
		t.Fatalf("port of the parsed item still bound: %v", err)
	}
	_ = ln.Close()
}

// Plan 399: ParseService errors after the listener is bound (here: unknown
// handler) close the listener.
func TestCreateServicesHandlerErrorFreesPort(t *testing.T) {
	if corelogger.Default() == nil {
		corelogger.SetDefault(xlogger.NewLogger(xlogger.LevelOption(corelogger.ErrorLevel), xlogger.OutputOption(io.Discard)))
	}
	addr := "127.0.0.1:" + strconv.Itoa(freeTCPPort(t))
	bad := []config.ServiceConfig{{Name: "399_4_1_tcp", Addr: addr, Handler: &config.HandlerConfig{Type: "no-such-handler-399"},
		Listener: &config.ListenerConfig{Type: "tcp"}}}
	if err := createServices(createServicesRequest{Data: bad}); err == nil {
		t.Fatal("want unknown handler error")
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("port still bound after a handler error: %v", err)
	}
	_ = ln.Close()
}
