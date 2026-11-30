package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"time"
)

//go:embed webdist/index.html webdist/mark.svg webdist/assets/index-*.js webdist/assets/index-*.css
var assets embed.FS

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	port := flag.Int("port", 38169, "本機連接埠（0 表示由系統分配）")
	dataDir := flag.String("data-dir", "", "資料目錄")
	noBrowser := flag.Bool("no-browser", false, "啟動時略過瀏覽器")
	dev := flag.Bool("dev", false, "允許本機 Vite 開發代理")
	showVersion := flag.Bool("version", false, "顯示版本")
	flag.Parse()
	if *showVersion {
		fmt.Println("TW Stock Monitor " + version)
		return nil
	}
	if *port < 0 || *port > 65535 {
		return errors.New("連接埠有誤")
	}
	if *dataDir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return err
		}
		*dataDir = filepath.Join(base, "TWStockMonitor")
	}
	if err := os.MkdirAll(*dataDir, 0700); err != nil {
		return err
	}
	lock, err := lockDirectory(*dataDir)
	if err != nil {
		return fmt.Errorf("無法鎖定資料目錄，請確認程式是否已啟動：%w", err)
	}
	defer lock.Close()
	ln, err := listenLoopback(strconv.Itoa(*port))
	if err != nil {
		return fmt.Errorf("無法啟用本機連接埠，請確認是否已被占用：%w", err)
	}
	defer ln.Close()

	db, err := openStore(filepath.Join(*dataDir, "monitor.sqlite"))
	if err != nil {
		return fmt.Errorf("無法開啟本機資料庫，請保留原檔以便檢查：%w", err)
	}
	defer db.db.Close()

	web, err := fs.Sub(assets, "webdist")
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	host := ln.Addr().String()
	app := newApp(ctx, stop, db, host, *dev)
	server := &http.Server{
		Handler: app.handler(web), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second,
		WriteTimeout: 40 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	done := make(chan struct{})
	go func() { defer close(done); app.autoLoop() }()
	defer func() { stop(); <-done }()

	fail := make(chan error, 1)
	go func() { fail <- server.Serve(ln) }()
	launchURL := "http://" + host + "/#session=" + app.token
	switch {
	case *noBrowser:
		fmt.Println(launchURL)
	default:
		if err := openBrowser(launchURL); err != nil {
			log.Printf("無法開啟預設瀏覽器：%v", err)
			fmt.Println(launchURL)
		}
	}
	select {
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			server.Close()
			return err
		}
		return nil
	case err := <-fail:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
