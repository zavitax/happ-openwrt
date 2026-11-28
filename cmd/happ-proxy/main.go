package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/zavitax/happ-openwrt/internal/proxy"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println(version)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "ctl" {
		control(os.Args[2:])
		return
	}
	flags := flag.NewFlagSet("happ-proxy", flag.ExitOnError)
	configPath := flags.String("config", "", "JSON config file; defaults to OpenWrt UCI")
	_ = flags.Parse(os.Args[1:])
	cfg, err := proxy.LoadConfig(*configPath)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	service, err := proxy.New(ctx, cfg, proxy.HPWNR{Path: cfg.HPWNR})
	if err != nil {
		log.Fatal(err)
	}
	var servers []*http.Server
	var listeners []net.Listener
	for _, address := range service.ListenAddresses() {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			log.Fatal(err)
		}
		listeners = append(listeners, listener)
		servers = append(servers, &http.Server{Addr: address, Handler: service, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10})
	}
	go service.RunRefreshLoop()
	failures := make(chan error, len(servers))
	for i, server := range servers {
		go func(server *http.Server, listener net.Listener) {
			if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
				failures <- err
			}
		}(server, listeners[i])
	}
	log.Printf("happ-proxy %s listening on %s", version, strings.Join(service.ListenAddresses(), ", "))
	select {
	case <-ctx.Done():
	case err := <-failures:
		log.Print(err)
		stop()
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, server := range servers {
		_ = server.Shutdown(shutdown)
	}
}

func control(args []string) {
	flags := flag.NewFlagSet("ctl", flag.ExitOnError)
	configPath := flags.String("config", "", "JSON config file; defaults to OpenWrt UCI")
	_ = flags.Parse(args)
	action := "status"
	if flags.NArg() > 0 {
		action = flags.Arg(0)
	}
	cfg, err := proxy.LoadConfig(*configPath)
	if err != nil {
		fmt.Println(`{"running":false,"error":"cannot read configuration"}`)
		return
	}
	path, method := "/status", "GET"
	if action == "refresh" {
		if flags.NArg() != 2 {
			fmt.Println(`{"error":"subscription id required"}`)
			return
		}
		path, method = "/refresh?id="+url.QueryEscape(flags.Arg(1)), "POST"
	} else if action != "status" {
		fmt.Println(`{"error":"unknown action"}`)
		return
	}
	client := &http.Client{Timeout: time.Duration(cfg.TimeoutSeconds+10) * time.Second}
	req, _ := http.NewRequest(method, "http://"+cfg.Address()+path, nil)
	response, err := client.Do(req)
	if err != nil {
		id, _ := proxy.ReadHWID(cfg.MachineIDFile)
		_ = json.NewEncoder(os.Stdout).Encode(map[string]interface{}{"running": false, "hwid": id, "port": cfg.Port, "listen_addresses": cfg.ListenerAddresses(), "error": "service is not reachable"})
		return
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil || !json.Valid(data) {
		fmt.Println(`{"error":"invalid service response"}`)
		return
	}
	fmt.Println(string(data))
}
