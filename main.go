// Command dye-chemical-rsl-zdhc-mrsl-compliance keeps a dye house's chemical
// register — every dye, auxiliary, pigment and finish, with its supplier, its
// CAS number, its test reports and when they run out — and answers the question
// a brand's chemical programme actually asks: can you show, for this order,
// that every chemical in it was checked against the list you are held to, at
// the version you are held to, with a report that was current while the goods
// were being dyed?
//
// It ships no restricted substance data of any kind. ZDHC's Manufacturing
// Restricted Substances List and a brand's own RSL are proprietary and
// versioned; the REACH candidate list is published and revised about twice a
// year; the restricted azo amines are an enumerated set in a named instrument.
// None of them is reproduced here, not one CAS number and not one limit,
// because a limit remembered wrongly is worse than no limit at all. The factory
// loads its own copy of each list it is held to, and every verdict names which
// list, which version, and the date that copy was loaded.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything in
// a plain JSON file on the same machine. It makes no outbound network
// connection of any kind.
//
// No report is ever uploaded or stored. Each report carries a reference — a
// path or a note in the operator's own words — to where the paper itself is.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./dye-chemical-rsl-zdhc-mrsl-compliance-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("dye-chemical-rsl-zdhc-mrsl-compliance: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("Dye & chemical RSL / ZDHC MRSL compliance register")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  lists     none ship with this tool; load your own copy of each list you are held to")
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
