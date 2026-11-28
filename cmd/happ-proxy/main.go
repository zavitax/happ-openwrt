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
	server := &http.Server{Addr: cfg.Address(), Handler: service, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	listener, err := net.Listen("tcp", cfg.Address())
	if err != nil {
		log.Fatal(err)
	}
	go service.RunRefreshLoop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("happ-proxy %s listening on %s", version, cfg.Address())
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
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
		_ = json.NewEncoder(os.Stdout).Encode(map[string]interface{}{"running": false, "hwid": id, "port": cfg.Port, "error": "service is not reachable"})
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
