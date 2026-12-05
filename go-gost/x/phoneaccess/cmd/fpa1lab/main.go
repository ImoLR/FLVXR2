// Command fpa1lab is a lab / interop helper for plan 396 (not part of the
// agent binary):
//
//	fpa1lab serve -out lab.json   phone-access server + echo "forward" services
//	                              on loopback; writes the plan a phone needs
//	fpa1lab phone -plan lab.json  the Go reference phone client on that plan
//	                              (prints its state every 5 s)
//	fpa1lab panel -url U -jwt T   the phone simulator against a (lab) panel:
//	                              POST /api/v1/phone-local/plan like the App,
//	                              reports busy ports (port-busy), refreshes the
//	                              plan every -refresh, serves its state on
//	                              -state 127.0.0.1:P (GET /state, POST /sleep
//	                              /wake /net /warm?on=0|1)
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"os/signal"
	"strconv"
	"time"

	"github.com/go-gost/core/handler"
	"github.com/go-gost/core/listener"
	"github.com/go-gost/core/metadata"
	tcpl "github.com/go-gost/x/listener/tcp"
	xlogger "github.com/go-gost/x/logger"
	"github.com/go-gost/x/phoneaccess"
	"github.com/go-gost/x/phoneaccess/client"
	xservice "github.com/go-gost/x/service"
)

type echo struct{}

func (echo) Init(metadata.Metadata) error { return nil }
func (echo) Handle(_ context.Context, c net.Conn, _ ...handler.HandleOption) error {
	defer c.Close()
	_, err := io.Copy(c, c)
	return err
}

func freePort() int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: fpa1lab serve|phone ...")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "serve":
		serve(os.Args[2:])
	case "phone":
		phone(os.Args[2:])
	case "panel":
		panelPhone(os.Args[2:])
	default:
		os.Exit(2)
	}
}

func serve(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	out := fs.String("out", "fpa1lab.json", "plan file to write")
	forwards := fs.Int("forwards", 2, "echo forwards")
	fs.Parse(args)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "fpa1lab"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(30 * 24 * time.Hour)}
	der, _ := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	kd, _ := x509.MarshalECPrivateKey(key)
	log := xlogger.NewLogger(xlogger.LevelOption("error"), xlogger.OutputOption(io.Discard))
	token := "lab-token-" + strconv.FormatInt(time.Now().Unix(), 36)
	plan := client.Plan{V: 1, Enabled: true, UpdatedAt: time.Now().UnixMilli(), Token: token,
		Params: client.Params{Floor: 2, Ceil: 8, IdleSleepS: 300}}
	users := map[string]phoneaccess.User{"1": {Tokens: []string{phoneaccess.TokenHash(token)}, Forwards: map[string]string{}}}
	paPort := freePort()
	plan.Entries = []client.Entry{{NodeID: 1, Name: "lab", Host: "127.0.0.1", Port: paPort, Pin: phoneaccess.CertPin(der)}}
	for i := 1; i <= *forwards; i++ {
		name := fmt.Sprintf("%d_1_0_tcp", i)
		port := freePort()
		ln := tcpl.NewListener(listener.AddrOption("127.0.0.1:"+strconv.Itoa(port)), listener.ServiceOption(name), listener.LoggerOption(log))
		if err := ln.Init(nil); err != nil {
			panic(err)
		}
		go xservice.NewService(name, ln, echo{}, xservice.LoggerOption(log)).Serve()
		users["1"].Forwards[strconv.Itoa(i)] = name
		plan.Forwards = append(plan.Forwards, client.Forward{ForwardID: int64(i), Name: "echo " + strconv.Itoa(i), NodeID: 1,
			EntryPort: port, LocalPort: freePort()})
	}
	st, err := phoneaccess.Default.SetConfig(phoneaccess.Config{Port: paPort,
		Cert: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		Key:  string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kd})), Users: users})
	if err != nil {
		panic(err)
	}
	b, _ := json.MarshalIndent(plan, "", "  ")
	if err := os.WriteFile(*out, b, 0o600); err != nil {
		panic(err)
	}
	fmt.Printf("fpa1lab: phone-access :%d listening=%v, plan → %s\n", paPort, st.Listening, *out)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	t := time.NewTicker(10 * time.Second)
	for {
		select {
		case <-sig:
			phoneaccess.Default.Close()
			return
		case <-t.C:
			s, r, f := phoneaccess.Default.Counters()
			fmt.Printf("fpa1lab: %+v streams=%d refused=%d authFails=%d\n", phoneaccess.Default.Status(), s, r, f)
		}
	}
}

func phone(args []string) {
	fs := flag.NewFlagSet("phone", flag.ExitOnError)
	planPath := fs.String("plan", "fpa1lab.json", "plan file")
	warm := fs.Bool("warm", true, "转发预热")
	fs.Parse(args)
	b, err := os.ReadFile(*planPath)
	if err != nil {
		panic(err)
	}
	var p client.Plan
	if err := json.Unmarshal(b, &p); err != nil {
		panic(err)
	}
	c := client.New(client.Options{Warm: *warm})
	c.Apply(p)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	t := time.NewTicker(5 * time.Second)
	for {
		select {
		case <-sig:
			c.Close()
			return
		case <-t.C:
			js, _ := json.Marshal(c.State())
			fmt.Println(string(js))
		}
	}
}
