package cmd

import (
	"context"
	// _ "embed" is required by the go:embed directive below to serve the web console
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"syscall"
	"time"

	"github.com/linuxsuren/http-downloader/docs"
	"github.com/spf13/cobra"
)

// webPortDrift bounds how many consecutive ports the console tries when the
// requested one is already in use
const webPortDrift = 10

//go:embed web/index.html
var webIndexHTML []byte

// handleLogo serves the project logo, the single source of it lives in
// docs/logo.svg
func (s *webServer) handleLogo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "max-age=86400")
	_, _ = w.Write(docs.LogoSVG)
}

func newWebCmd(ctx context.Context) (cmd *cobra.Command) {
	opt := &webOption{
		server: newWebServer(ctx),
	}
	cmd = &cobra.Command{
		Use:     "web",
		Short:   "Start a web server to manage the installed tools",
		Example: "hd web --port 8080",
		RunE:    opt.runE,
		GroupID: coreGroup.ID,
	}
	flags := cmd.Flags()
	flags.StringVarP(&opt.Listen, "listen", "", "127.0.0.1", "The address to listen on")
	flags.IntVarP(&opt.Port, "port", "p", 8080, "The port to listen on")
	return
}

type webOption struct {
	Listen string
	Port   int
	server *webServer
}

func (o *webOption) runE(cmd *cobra.Command, args []string) (err error) {
	listener, port, err := listenWithDrift(o.Listen, o.Port, webPortDrift)
	if err != nil {
		return err
	}
	return o.serve(cmd, listener, port)
}

// serve announces the console and serves it on the bound listener
func (o *webOption) serve(cmd *cobra.Command, listener net.Listener, port int) (err error) {
	if o.Port != 0 && port != o.Port {
		cmd.Printf("port %d is in use, moved to port %d\n", o.Port, port)
	}
	cmd.Printf("web server is running at http://%s\n", listener.Addr().String())
	// the web service detection must not report the console itself as the
	// endpoint of a started tool
	o.server.selfPort = port
	// use an explicit http.Server so that timeouts are always set
	server := &http.Server{
		Handler:           o.server.routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	return server.Serve(listener)
}

// portRange returns the consecutive ports to try starting at port. A port of
// 0 asks the system for a free port, so it stays the only candidate.
func portRange(port, attempts int) (ports []int) {
	if port == 0 {
		return []int{0}
	}
	if attempts < 1 {
		attempts = 1
	}
	last := port + attempts - 1
	if last > 65535 {
		last = 65535
	}
	for candidate := port; candidate <= last; candidate++ {
		ports = append(ports, candidate)
	}
	return
}

// listenWithDrift binds the first free TCP port in the range which starts at
// port. Only an address that is already in use moves the console to the next
// port, any other listen error is returned immediately. A port of 0 asks the
// system for a free port and is never drifted.
func listenWithDrift(host string, port, attempts int) (listener net.Listener, actual int, err error) {
	if port < 0 || port > 65535 {
		return nil, 0, fmt.Errorf("invalid port %d, it must be between 0 and 65535", port)
	}
	ports := portRange(port, attempts)
	for _, candidate := range ports {
		listener, err = net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(candidate)))
		if err == nil {
			return listener, listener.Addr().(*net.TCPAddr).Port, nil
		}
		// an address in use is the only error which moves to the next port
		if !errors.Is(err, syscall.EADDRINUSE) {
			return nil, 0, err
		}
	}
	return nil, 0, fmt.Errorf("ports %d to %d are all in use, please pick another one with --port",
		ports[0], ports[len(ports)-1])
}

// toolItem is the API view of an installed tool
type toolItem struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Org         string `json:"org,omitempty"`
	Repo        string `json:"repo,omitempty"`
	InstalledAt string `json:"installed_at,omitempty"`
	Directory   string `json:"directory,omitempty"`
	Upgradable  bool   `json:"upgradable"`
	// LaunchCommand is the argument string the web console passes to the
	// binary when the tool starts
	LaunchCommand string `json:"launch_command,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// writeError returns a stable error code with a human readable message,
// the technical root cause only goes into the server log
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}

func decodeJSON(r *http.Request, target interface{}) (err error) {
	return json.NewDecoder(r.Body).Decode(target)
}
